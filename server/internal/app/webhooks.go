package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Webhooks: tools post into a channel with a secret URL, in Discord's format, so existing
// integrations (GitHub, Grafana, game servers) work by swapping the URL. Managed by members with
// MANAGE_CHANNELS. avatar_url is ignored on purpose: the server never fetches outside URLs for it.

// WebhookPost is the Discord-compatible body (the parts we use).
type WebhookPost struct {
	Content  string `json:"content"`
	Username string `json:"username"`
	Embeds   []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		URL         string `json:"url"`
		Fields      []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"fields"`
		Footer *struct {
			Text string `json:"text"`
		} `json:"footer"`
	} `json:"embeds"`
}

// webhookBody turns content + embeds into one message text (embeds become markdown blocks).
func webhookBody(p *WebhookPost) string {
	parts := []string{}
	if c := strings.TrimSpace(p.Content); c != "" {
		parts = append(parts, c)
	}
	for _, e := range p.Embeds {
		b := []string{}
		if e.Title != "" {
			b = append(b, "**"+strings.TrimSpace(e.Title)+"**")
		}
		if e.URL != "" {
			b = append(b, e.URL)
		}
		if e.Description != "" {
			b = append(b, strings.TrimSpace(e.Description))
		}
		for _, f := range e.Fields {
			b = append(b, "**"+strings.TrimSpace(f.Name)+":** "+strings.TrimSpace(f.Value))
		}
		if e.Footer != nil && e.Footer.Text != "" {
			b = append(b, "_"+strings.TrimSpace(e.Footer.Text)+"_")
		}
		if len(b) > 0 {
			parts = append(parts, strings.Join(b, "\n"))
		}
	}
	return strings.Join(parts, "\n\n")
}

type hookRate struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

// allow: at most 30 posts per minute per webhook.
func (r *hookRate) allow(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hits == nil {
		r.hits = map[string][]time.Time{}
	}
	now := time.Now()
	keep := r.hits[id][:0]
	for _, t := range r.hits[id] {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 30 {
		r.hits[id] = keep
		return false
	}
	r.hits[id] = append(keep, now)
	return true
}

// PostWebhook checks the secret, renders the post and sends it to the channel.
func (a *App) PostWebhook(id, token string, p *WebhookPost) (*store.Message, error) {
	tok, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, store.ErrNotFound
	}
	w, err := a.Store.WebhookFor(id, tok)
	if err != nil {
		return nil, err
	}
	if !a.hookRate.allow(id) {
		return nil, proto.Err("rate_limited", "too many posts from this webhook (30 per minute)")
	}
	body := webhookBody(p)
	if body == "" {
		return nil, proto.Err("bad_request", "empty message: send content or embeds")
	}
	if utf8.RuneCountInString(body) > a.C().Limits.MaxMessageChars {
		body = string([]rune(body)[:a.C().Limits.MaxMessageChars])
	}
	name := strings.TrimSpace(p.Username)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		name = w.Name
	}
	m, err := a.Store.CreateWebhookMessage(w, name, body)
	if err != nil {
		return nil, err
	}
	a.Hub.Broadcast(w.ChannelID, "msg.new", map[string]any{"message": m})
	return m, nil
}

func (a *App) registerWebhooks() {
	a.Hub.Register("webhook.list", a.webhookList)
	a.Hub.Register("webhook.create", a.webhookCreate)
	a.Hub.Register("webhook.update", a.webhookUpdate)
	a.Hub.Register("webhook.delete", a.webhookDelete)
}

func (a *App) webhookList(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	ws, err := a.Store.Webhooks()
	if err != nil {
		return nil, err
	}
	return map[string]any{"webhooks": ws}, nil
}

func (a *App) webhookCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		Name      string `json:"name"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	ch, err := a.Store.Channel(req.ChannelID)
	if err != nil || ch.Kind != "text" {
		return nil, proto.Err("not_found", "no such text channel")
	}
	if err := a.need(s.Key(), ch.ID, perm.MANAGE_CHANNELS|perm.VIEW); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return nil, proto.Err("bad_request", "name must be 1..80 characters")
	}
	idb, tok := make([]byte, 9), make([]byte, 32)
	rand.Read(idb)
	rand.Read(tok)
	id := base64.RawURLEncoding.EncodeToString(idb)
	sum := sha256.Sum256(tok)
	if err := a.Store.CreateWebhook(id, ch.ID, name, sum[:], s.Key()); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "webhook.create", name, fmt.Sprint(ch.ID))
	token := base64.RawURLEncoding.EncodeToString(tok)
	// The token is shown once; the server keeps only its hash.
	return map[string]any{"id": id, "token": token, "path": "/api/webhooks/" + id + "/" + token}, nil
}

func (a *App) webhookUpdate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return nil, proto.Err("bad_request", "name must be 1..80 characters")
	}
	return nil, a.Store.RenameWebhook(req.ID, name)
}

func (a *App) webhookDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID string `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "webhook.delete", req.ID, "")
	return nil, a.Store.DeleteWebhook(req.ID)
}
