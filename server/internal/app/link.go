package app

import (
	"bytes"
	"crypto/ed25519"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"decibel/internal/directory"
	"decibel/internal/hub"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Linked channels (spec docs/superpowers/specs/2026-11-27-community-part2-design.md §3): one text
// channel shared with a channel on another server. The two servers talk directly, TLS pinned to each
// other's fingerprint; each keeps its own copy and moderation. Messages that arrived over a link
// carry origin "link:<server name>" and are never sent on.

const linkOrigin = "link:"

func (a *App) registerLinks() {
	// messages that waited in the outbox when the server stopped
	go func() {
		time.Sleep(5 * time.Second)
		for _, id := range a.Store.LinksWithOutbox() {
			a.kickLink(id)
		}
	}()
	a.Hub.Register("link.offer", a.linkOffer)
	a.Hub.Register("link.accept", a.linkAccept)
	a.Hub.Register("link.list", a.linkList)
	a.Hub.Register("link.remove", a.linkRemove)
	a.Hub.Register("link.mute", a.linkMute)
}

func secret() string {
	b := make([]byte, 24)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// selfBase: how another server reaches this one (https://host:port; plain http only in --dev).
func (a *App) selfBase() string {
	u, err := url.Parse(a.InviteLinkNoCode())
	if err != nil {
		return ""
	}
	if a.Dev {
		return "http://" + u.Host
	}
	return "https://" + u.Host
}

func (a *App) needManageServer(s *hub.Session, channelID int64) (*store.Channel, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	ch, err := a.Store.Channel(channelID)
	if err != nil || ch == nil {
		return nil, proto.Err("not_found", "no such channel")
	}
	if ch.Kind != "text" {
		return nil, proto.Err("bad_request", "only text channels can be linked")
	}
	return ch, nil
}

// link.offer: a one-time code (24 h) another server's admin pastes to link one of their channels with this one.
func (a *App) linkOffer(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if _, err := a.needManageServer(s, req.ChannelID); err != nil {
		return nil, err
	}
	if a.Store.LinkForChannel(req.ChannelID) != nil {
		return nil, proto.Err("exists", "this channel is already linked")
	}
	k := secret()
	if err := a.Store.AddLinkOffer(k, req.ChannelID, time.Now().Add(24*time.Hour).UnixMilli()); err != nil {
		return nil, err
	}
	base, _ := url.Parse(a.selfBase())
	scheme := "decibel-link"
	if base.Scheme == "http" {
		scheme = "decibel-link+http"
	}
	code := fmt.Sprintf("%s://%s/?fp=%s&k=%s", scheme, base.Host, a.FP, k)
	a.Store.Audit(s.Key(), "link.offer", fmt.Sprint(req.ChannelID), "")
	return map[string]any{"code": code}, nil
}

type linkCode struct{ base, fp, k string }

func parseLinkCode(code string) (linkCode, error) {
	u, err := url.Parse(strings.TrimSpace(code))
	if err != nil || u.Host == "" {
		return linkCode{}, errors.New("that isn't a link code")
	}
	c := linkCode{fp: u.Query().Get("fp"), k: u.Query().Get("k")}
	switch u.Scheme {
	case "decibel-link":
		c.base = "https://" + u.Host
	case "decibel-link+http":
		c.base = "http://" + u.Host
	default:
		return linkCode{}, errors.New("that isn't a link code (it starts with decibel-link://)")
	}
	if c.fp == "" || c.k == "" {
		return linkCode{}, errors.New("the link code is incomplete")
	}
	return c, nil
}

// link.accept: this server takes another server's link code for one of its own channels.
func (a *App) linkAccept(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		Code      string `json:"code"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	ch, err := a.needManageServer(s, req.ChannelID)
	if err != nil {
		return nil, err
	}
	if a.Store.LinkForChannel(req.ChannelID) != nil {
		return nil, proto.Err("exists", "this channel is already linked")
	}
	c, err := parseLinkCode(req.Code)
	if err != nil {
		return nil, proto.Err("bad_request", err.Error())
	}
	if c.fp == a.FP {
		return nil, proto.Err("bad_request", "that code is from this server")
	}
	mine := secret()
	body, _ := json.Marshal(map[string]any{"k": c.k, "base": a.selfBase(), "fp": a.FP, "name": a.C().Server.Name, "channel": ch.Name, "secret": mine})
	var out struct {
		Name    string `json:"name"`
		Channel string `json:"channel"`
		Error   string `json:"error"`
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := a.peerPost(ctx, c.base, c.fp, "/api/link/accept", "", body, &out); err != nil {
		return nil, proto.Err("peer", "the other server said no: "+err.Error())
	}
	l := store.Link{ChannelID: ch.ID, PeerBase: c.base, PeerFP: c.fp, PeerName: trimRunes(out.Name, 64), PeerChannel: trimRunes(out.Channel, 64), OutSecret: c.k}
	if _, err := a.Store.AddLink(l, mine); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "link.accept", fmt.Sprint(ch.ID), l.PeerName)
	a.Hub.BroadcastAll("link.changed", map[string]any{"channel_id": ch.ID})
	return map[string]any{"peer_name": l.PeerName, "peer_channel": l.PeerChannel}, nil
}

func (a *App) linkList(s *hub.Session, d json.RawMessage) (any, error) {
	ls, err := a.Store.Links()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, l := range ls {
		if a.Perms(s.Key(), l.ChannelID)&perm.VIEW == 0 {
			continue
		}
		out = append(out, map[string]any{"channel_id": l.ChannelID, "peer_name": l.PeerName, "peer_channel": l.PeerChannel, "peer_base": l.PeerBase, "since": l.CreatedAt, "muted": l.Muted})
	}
	return map[string]any{"links": out}, nil
}

// linkMute: stop showing (or show again) what the other server sends; our messages still go out.
func (a *App) linkMute(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
		Muted     bool  `json:"muted"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	l := a.Store.LinkForChannel(req.ChannelID)
	if l == nil {
		return nil, proto.Err("not_found", "this channel isn't linked")
	}
	if err := a.Store.SetLinkMuted(l.ID, req.Muted); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "link.mute", fmt.Sprint(req.ChannelID), fmt.Sprint(req.Muted))
	a.Hub.BroadcastAll("link.changed", map[string]any{"channel_id": req.ChannelID})
	return map[string]any{}, nil
}

func (a *App) linkRemove(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	l := a.Store.LinkForChannel(req.ChannelID)
	if l == nil {
		return nil, proto.Err("not_found", "this channel isn't linked")
	}
	a.Store.RemoveLink(l.ID)
	go func() { // tell the other side (best effort)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for i := 0; i < 3; i++ {
			if a.peerPost(ctx, l.PeerBase, l.PeerFP, "/api/link/remove", l.OutSecret, []byte("{}"), nil) == nil {
				return
			}
			time.Sleep(2 * time.Second)
		}
	}()
	a.Store.Audit(s.Key(), "link.remove", fmt.Sprint(req.ChannelID), l.PeerName)
	a.Hub.BroadcastAll("link.changed", map[string]any{"channel_id": req.ChannelID})
	return map[string]any{}, nil
}

// peerPost calls another server (TLS pinned to fp); out gets the JSON answer.
func (a *App) peerPost(ctx context.Context, base, fp, path, bearer string, body []byte, out any) error {
	req, _ := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := directory.PinnedClient(fp, 20*time.Second).Do(req)
	if err != nil {
		if errors.Is(err, directory.ErrKeyChanged) {
			return errors.New("it answered with another server's key")
		}
		return err
	}
	defer res.Body.Close()
	var e struct {
		Error string `json:"error"`
	}
	if res.StatusCode != 200 {
		json.NewDecoder(http.MaxBytesReader(nil, res.Body, 64<<10)).Decode(&e)
		if e.Error == "" {
			e.Error = fmt.Sprintf("answered %d", res.StatusCode)
		}
		return errors.New(e.Error)
	}
	if out != nil {
		return json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(out)
	}
	return nil
}

// ---- incoming (mounted by web: POST /api/link/accept|msg|remove) ----

// LinkHTTP answers another server. Errors come back as {"error": "..."}.
func (a *App) LinkHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	fail := func(code int, msg string) { reply(code, map[string]string{"error": msg}) }
	if r.Method != "POST" {
		fail(405, "POST only")
		return
	}
	// Rate limit by address only where no valid link secret is shown (accepting codes, wrong secrets):
	// a real link's own traffic comes in bursts (a file, then its message).
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	path := strings.TrimPrefix(r.URL.Path, "/api/link/")
	if path == "accept" || a.Store.LinkBySecret(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) == nil {
		if ok, _ := a.Limiter.Allow("link|"+ip, 2); !ok {
			fail(429, "slow down")
			return
		}
	}
	var body io.Reader = r.Body
	if !strings.HasSuffix(r.URL.Path, "/file") {
		body = http.MaxBytesReader(w, r.Body, 256<<10)
	}
	switch strings.TrimPrefix(r.URL.Path, "/api/link/") {
	case "accept":
		var req struct{ K, Base, FP, Name, Channel, Secret string }
		if json.NewDecoder(body).Decode(&req) != nil || req.Secret == "" || req.FP == "" {
			fail(400, "bad request")
			return
		}
		u, err := url.Parse(req.Base)
		if err != nil || u.Host == "" || (u.Scheme != "https" && !(a.Dev && u.Scheme == "http")) {
			fail(400, "bad address")
			return
		}
		chID := a.Store.TakeLinkOffer(req.K)
		if chID == 0 {
			fail(403, "the link code is unknown, used or expired")
			return
		}
		ch, _ := a.Store.Channel(chID)
		if ch == nil || a.Store.LinkForChannel(chID) != nil {
			fail(409, "that channel is already linked")
			return
		}
		l := store.Link{ChannelID: chID, PeerBase: u.Scheme + "://" + u.Host, PeerFP: strings.ToUpper(req.FP), PeerName: trimRunes(req.Name, 64), PeerChannel: trimRunes(req.Channel, 64), OutSecret: req.Secret}
		if _, err := a.Store.AddLink(l, req.K); err != nil {
			fail(500, "couldn't save the link")
			return
		}
		a.Store.Audit(a.Key.Public().(ed25519.PublicKey), "link.accepted", fmt.Sprint(chID), l.PeerName)
		a.Hub.BroadcastAll("link.changed", map[string]any{"channel_id": chID})
		reply(200, map[string]any{"name": a.C().Server.Name, "channel": ch.Name})
	case "file":
		l := a.Store.LinkBySecret(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if l == nil {
			fail(403, "unknown link")
			return
		}
		limit := int64(a.C().Limits.UploadMaxMB) << 20
		f, err := a.Files.Put(store.LinkKey(l.ID), http.MaxBytesReader(w, r.Body, limit+1024), limit)
		if err != nil {
			var pe *proto.Error
			if errors.As(err, &pe) {
				fail(413, pe.Msg)
				return
			}
			fail(500, "couldn't store the file")
			return
		}
		reply(200, map[string]any{"hash": f.Hash, "mime": f.Mime})
	case "msg", "remove":
		l := a.Store.LinkBySecret(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if l == nil {
			fail(403, "unknown link")
			return
		}
		if strings.HasSuffix(r.URL.Path, "remove") {
			a.Store.RemoveLink(l.ID)
			a.Hub.BroadcastAll("link.changed", map[string]any{"channel_id": l.ChannelID, "removed_by_peer": true})
			reply(200, map[string]any{})
			return
		}
		var m linkMsg
		if json.NewDecoder(body).Decode(&m) != nil {
			fail(400, "bad request")
			return
		}
		if !a.linkInAllowed(l.ID) {
			fail(429, "slow down")
			return
		}
		if l.Muted {
			reply(200, map[string]any{}) // muted here: taken and dropped
			return
		}
		if err := a.linkIn(l, m); err != nil {
			fail(400, err.Error())
			return
		}
		reply(200, map[string]any{})
	default:
		fail(404, "not found")
	}
}

type linkMsg struct {
	Op    string             `json:"op"` // new | edit | delete
	Ref   int64              `json:"ref"`
	Name  string             `json:"name"`
	Body  string             `json:"body"`
	Files []store.Attachment `json:"files,omitempty"` // already sent with /api/link/file (same hash there)
	// A reply: to a message written on the sending server (its id there), or to one the receiver
	// wrote itself (the receiver's own id).
	ReplyMine  int64 `json:"reply_mine,omitempty"`
	ReplyYours int64 `json:"reply_yours,omitempty"`
}

func (a *App) linkIn(l *store.Link, m linkMsg) error {
	max := a.C().Limits.MaxMessageChars
	body := neutralizeMentions(m.Body)
	if utf8.RuneCountInString(body) > max {
		body = string([]rune(body)[:max])
	}
	switch m.Op {
	case "new":
		var atts []store.Attachment
		for _, f := range m.Files {
			if len(atts) >= 10 {
				break
			}
			if meta := a.Store.File(f.Hash); meta != nil {
				name := trimRunes(strings.TrimSpace(f.Name), 120)
				if name == "" {
					name = "file"
				}
				atts = append(atts, store.Attachment{Hash: meta.Hash, Name: name, Mime: meta.Mime, Size: meta.Size, Kind: f.Kind})
			}
		}
		if body == "" && len(atts) == 0 {
			return errors.New("empty message")
		}
		if a.Store.LinkMsg(l.ID, m.Ref) != 0 {
			return nil // already have it (a retry)
		}
		name := strings.TrimSpace(m.Name)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			name = "Someone"
		}
		var replyTo *int64
		if m.ReplyYours != 0 {
			if rm, err := a.Store.Message(m.ReplyYours); err == nil && rm != nil && rm.ChannelID == l.ChannelID {
				replyTo = &rm.ID
			}
		} else if m.ReplyMine != 0 {
			if id := a.Store.LinkMsg(l.ID, m.ReplyMine); id != 0 {
				replyTo = &id
			}
		}
		id, err := a.Store.ImportMessage(l.ChannelID, store.LinkKey(l.ID), name, linkOrigin+l.PeerName, body, replyTo, time.Now().UnixMilli(), atts)
		if err != nil {
			return err
		}
		a.Store.SetLinkMsg(l.ID, m.Ref, id)
		if msg, err := a.Store.Message(id); err == nil {
			a.Hub.Broadcast(l.ChannelID, "msg.new", map[string]any{"message": msg})
		}
	case "edit":
		id := a.Store.LinkMsg(l.ID, m.Ref)
		if id == 0 || body == "" {
			return nil
		}
		a.Store.EditMessage(id, body)
		if msg, err := a.Store.Message(id); err == nil {
			a.Hub.Broadcast(l.ChannelID, "msg.edited", map[string]any{"message": msg})
		}
	case "delete":
		if id := a.Store.LinkMsg(l.ID, m.Ref); id != 0 {
			a.Store.DeleteMessage(id)
			a.Hub.Broadcast(l.ChannelID, "msg.deleted", map[string]any{"id": id, "channel_id": l.ChannelID})
		}
	default:
		return errors.New("unknown op")
	}
	return nil
}

// neutralizeMentions: @everyone / @here from another server never ping this one.
func neutralizeMentions(s string) string {
	s = strings.ReplaceAll(s, "@everyone", "@\u200beveryone")
	return strings.ReplaceAll(s, "@here", "@\u200bhere")
}

// ---- outgoing ----

type linkQueue struct {
	mu    sync.Mutex
	kicks map[int64]chan struct{}
	in    map[int64]*linkWindow // incoming messages per link, for LinkInPerMinute
}

type linkWindow struct {
	start time.Time
	n     int
}

// LinkInPerMinute: what one linked server may send a minute. More is refused ("slow down"); an honest
// server's outbox simply retries later, a flooding one gets nowhere.
const LinkInPerMinute = 60

func (a *App) linkInAllowed(linkID int64) bool {
	a.linkQ.mu.Lock()
	defer a.linkQ.mu.Unlock()
	if a.linkQ.in == nil {
		a.linkQ.in = map[int64]*linkWindow{}
	}
	w := a.linkQ.in[linkID]
	if w == nil || time.Since(w.start) >= time.Minute {
		w = &linkWindow{start: time.Now()}
		a.linkQ.in[linkID] = w
	}
	w.n++
	return w.n <= LinkInPerMinute
}

// linkGiveUp: how long a message waits for an unreachable peer (kept in the outbox across restarts).
const linkGiveUp = 24 * time.Hour

// linkOut sends a new/edited/deleted message in a linked channel to the peer (queued, retried 15 min).
func (a *App) linkOut(op string, m *store.Message) {
	if m == nil || m.ThreadID != nil || strings.HasPrefix(m.Origin, linkOrigin) {
		return
	}
	l := a.Store.LinkForChannel(m.ChannelID)
	if l == nil {
		return
	}
	lm := linkMsg{Op: op, Ref: m.ID}
	if op != "delete" {
		lm.Body = m.Body
		if op == "new" {
			lm.Files = m.Attachments
			if m.ReplyTo != nil {
				if ref := a.Store.LinkRef(l.ID, *m.ReplyTo); ref != 0 {
					lm.ReplyYours = ref
				} else {
					lm.ReplyMine = *m.ReplyTo
				}
			}
		}
		lm.Name = m.Webhook
		if lm.Name == "" {
			lm.Name = a.Store.ProfileName(m.AuthorKey)
		}
	}
	doc, _ := json.Marshal(lm)
	if err := a.Store.AddLinkOut(l.ID, string(doc)); err != nil {
		log.Printf("link %d: couldn't queue a message: %v", l.ID, err)
		return
	}
	a.kickLink(l.ID)
}

// kickLink wakes (or starts) the sender of a link.
func (a *App) kickLink(linkID int64) {
	a.linkQ.mu.Lock()
	if a.linkQ.kicks == nil {
		a.linkQ.kicks = map[int64]chan struct{}{}
	}
	k, ok := a.linkQ.kicks[linkID]
	if !ok {
		k = make(chan struct{}, 1)
		a.linkQ.kicks[linkID] = k
		go a.linkSender(linkID, k)
	}
	a.linkQ.mu.Unlock()
	select {
	case k <- struct{}{}:
	default:
	}
}

// linkSender delivers one link's outbox in order, retrying each message with backoff for up to a day.
func (a *App) linkSender(linkID int64, kick chan struct{}) {
	defer func() { a.linkQ.mu.Lock(); delete(a.linkQ.kicks, linkID); a.linkQ.mu.Unlock() }()
	wait := time.Second
	for {
		l := a.Store.LinkByID(linkID)
		if l == nil {
			return // unlinked: its outbox went with it
		}
		id, doc, firstAt := a.Store.NextLinkOut(linkID)
		if id == 0 {
			select {
			case <-kick:
				continue
			case <-time.After(10 * time.Minute):
				return // idle: the next message starts a new sender
			}
		}
		var m linkMsg
		json.Unmarshal([]byte(doc), &m)
		if m.Op == "new" && len(m.Files) > 0 {
			m = a.linkSendFiles(*l, m)
			b, _ := json.Marshal(m)
			a.Store.UpdateLinkOut(id, string(b)) // files are there now; a retry sends only the message
		}
		body, _ := json.Marshal(m)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := a.peerPost(ctx, l.PeerBase, l.PeerFP, "/api/link/msg", l.OutSecret, body, nil)
		cancel()
		if err == nil || strings.Contains(err.Error(), "unknown link") || time.Since(time.UnixMilli(firstAt)) > linkGiveUp {
			if err != nil {
				log.Printf("link %d to %s: gave up on a message: %v", l.ID, l.PeerName, err)
			}
			a.Store.DoneLinkOut(id)
			wait = time.Second
			continue
		}
		select {
		case <-time.After(wait):
		case <-kick:
		}
		if wait < 5*time.Minute {
			wait *= 2
		}
	}
}

// linkSendFiles uploads a message's files to the peer; files it won't take become a "(file: name)" line.
func (a *App) linkSendFiles(l store.Link, m linkMsg) linkMsg {
	var sent []store.Attachment
	for _, f := range m.Files {
		ok := false
		if data, err := os.ReadFile(a.Files.Path(f.Hash)); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			req, _ := http.NewRequestWithContext(ctx, "POST", l.PeerBase+"/api/link/file", bytes.NewReader(data))
			req.Header.Set("Authorization", "Bearer "+l.OutSecret)
			req.Header.Set("Content-Type", "application/octet-stream")
			if res, err := directory.PinnedClient(l.PeerFP, 2*time.Minute).Do(req); err == nil {
				ok = res.StatusCode == 200
				res.Body.Close()
			}
			cancel()
		}
		if ok {
			sent = append(sent, f)
		} else {
			m.Body = strings.TrimSpace(m.Body + fmt.Sprintf("\n(file: %s)", f.Name))
		}
	}
	m.Files = sent
	return m
}
