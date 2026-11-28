package admin

// "Bring over a Discord server": the owner pastes their own bot token and the Discord server id; the
// panel shows what would be created (preview), then creates it in the running server (apply), so
// connected members see the new channels at once. The token is used for these two requests only and
// is never stored. Messages and members are not copied (people join with an invite).

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"decibel/internal/discordimport"
)

var snowflake = regexp.MustCompile(`^[0-9]{15,21}$`)

type discordReq struct {
	Guild string `json:"guild"`
	Token string `json:"token"`
	Again bool   `json:"again"`
	// History also copies the messages (a background job); Files also their attachments.
	History bool `json:"history"`
	Files   bool `json:"files"`
}

func (p *Panel) discordClient(w http.ResponseWriter, r *http.Request, s session) (*discordimport.Client, discordReq, bool) {
	var req discordReq
	if !p.owner(s) {
		jsonErr(w, 403, "Only the owner can bring over a Discord server.")
		return nil, req, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return nil, req, false
	}
	req.Guild, req.Token = strings.TrimSpace(req.Guild), strings.TrimSpace(req.Token)
	req.Token = strings.TrimPrefix(req.Token, "Bot ")
	if !snowflake.MatchString(req.Guild) {
		jsonErr(w, 400, "The Discord server id is a long number (15 to 21 digits). In Discord: Settings > Advanced > Developer Mode on, then right-click the server > Copy Server ID.")
		return nil, req, false
	}
	if req.Token == "" || len(req.Token) > 200 {
		jsonErr(w, 400, "Paste your bot's token (Discord Developer Portal > your application > Bot > Reset Token).")
		return nil, req, false
	}
	return &discordimport.Client{Token: req.Token, API: p.DiscordAPI, CDN: p.DiscordCDN}, req, true
}

func discordErr(err error) string {
	m := err.Error()
	switch {
	case strings.Contains(m, "401"):
		return "Discord didn't accept the token. Copy it again (Reset Token gives a new one)."
	case strings.Contains(m, "403"), strings.Contains(m, "404"):
		return "The bot can't see that Discord server. Add the bot to the server first (the link above), and check the server id."
	}
	return "Couldn't read the Discord server: " + m
}

// discordPreview: what would be created. Also used to check the token and id.
func (p *Panel) discordPreview(w http.ResponseWriter, r *http.Request, s session) {
	c, req, ok := p.discordClient(w, r, s)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	g, chs, err := c.Fetch(ctx, req.Guild)
	if err != nil {
		jsonErr(w, 502, discordErr(err))
		return
	}
	writeJSON(w, 200, map[string]any{"plan": discordimport.MakePlan(g, chs), "done_before": p.A.Store.Meta("discord_import:" + req.Guild)})
}

// discordJob is the running (or last) message history import. One at a time; the token lives only
// in the job's closure while it runs.
type discordJob struct {
	Guild    string                 `json:"guild"`
	Running  bool                   `json:"running"`
	Progress discordimport.Progress `json:"progress"`
	Error    string                 `json:"error,omitempty"`
	Started  int64                  `json:"started"`
	Ended    int64                  `json:"ended,omitempty"`
	cancel   context.CancelFunc
}

// discordApply creates the structure (unless it came over before), then starts the history job
// when asked. Members see the new channels at once; the history fills in while they watch.
func (p *Panel) discordApply(w http.ResponseWriter, r *http.Request, s session) {
	c, req, ok := p.discordClient(w, r, s)
	if !ok {
		return
	}
	p.mu.Lock()
	busy := p.dJob != nil && p.dJob.Running
	p.mu.Unlock()
	if busy {
		jsonErr(w, 409, "An import is still running. Wait for it or stop it first.")
		return
	}
	key := "discord_import:" + req.Guild
	before := p.A.Store.Meta(key) != ""
	if before && !req.Again && !req.History {
		jsonErr(w, 409, "This Discord server was already brought over. Doing it again creates every channel and role a second time.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	g, chs, err := c.Fetch(ctx, req.Guild)
	if err != nil {
		jsonErr(w, 502, discordErr(err))
		return
	}
	var log []string
	chMap := map[string]int64{}
	if !before || req.Again {
		logf := func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }
		chMap, err = c.Apply(ctx, p.A.Store, p.A.Files, p.A.Key.Public().(ed25519.PublicKey), g, chs, logf)
		p.A.StructureChanged()
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": "Stopped partway: " + err.Error() + ". What was created so far stays; check the channel list before trying again.", "log": log})
			return
		}
		b, _ := json.Marshal(chMap)
		p.A.Store.SetMeta("discord_chmap:"+req.Guild, string(b))
		p.A.Store.SetMeta(key, time.Now().UTC().Format(time.RFC3339))
		p.A.Store.Audit(p.actor(s), "discord.import", g.Name, fmt.Sprintf("%d steps", len(log)))
	} else if err := json.Unmarshal([]byte(p.A.Store.Meta("discord_chmap:"+req.Guild)), &chMap); err != nil || len(chMap) == 0 {
		jsonErr(w, 409, "This server came over before Decibel remembered which channel is which, so the history can't be matched. Bring it over again into a fresh server.")
		return
	}
	job := false
	if req.History {
		p.startHistory(c, g, chs, chMap, req.Files, p.actor(s))
		job = true
	}
	writeJSON(w, 200, map[string]any{"log": log, "guild": g.Name, "job": job})
}

func (p *Panel) startHistory(c *discordimport.Client, g *discordimport.Guild, chs []discordimport.Channel, chMap map[string]int64, withFiles bool, actor ed25519.PublicKey) {
	ctx, cancel := context.WithCancel(context.Background())
	j := &discordJob{Guild: g.Name, Running: true, Started: time.Now().UnixMilli(), cancel: cancel}
	p.mu.Lock()
	p.dJob = j
	p.mu.Unlock()
	opt := discordimport.HistoryOptions{Files: withFiles, MaxFile: int64(p.A.C().Limits.UploadMaxMB) << 20, By: p.A.Key.Public().(ed25519.PublicKey)}
	go func() {
		defer cancel()
		last := time.Now()
		pr, err := c.History(ctx, p.A.Store, p.A.Files, g, chs, chMap, opt, func(pr discordimport.Progress) {
			p.mu.Lock()
			j.Progress = pr
			p.mu.Unlock()
			// Let members see the history grow now and then (not on every page).
			if time.Since(last) > 5*time.Second {
				last = time.Now()
				p.A.StructureChanged()
			}
		})
		p.mu.Lock()
		j.Progress, j.Running, j.Ended = pr, false, time.Now().UnixMilli()
		if err != nil {
			j.Error = err.Error()
			if ctx.Err() != nil {
				j.Error = "Stopped. What was copied so far stays."
			}
		}
		p.mu.Unlock()
		p.A.StructureChanged()
		p.A.Store.Audit(actor, "discord.history", g.Name, fmt.Sprintf("%d messages, %d files", pr.Messages, pr.Files))
	}()
}

// discordStatus: the history job's progress (for the panel to poll).
func (p *Panel) discordStatus(w http.ResponseWriter, r *http.Request, s session) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dJob == nil {
		writeJSON(w, 200, map[string]any{"job": nil})
		return
	}
	j := *p.dJob
	j.Progress.Notes = append([]string(nil), j.Progress.Notes...)
	writeJSON(w, 200, map[string]any{"job": j})
}

func (p *Panel) discordCancel(w http.ResponseWriter, r *http.Request, s session) {
	if !p.owner(s) {
		jsonErr(w, 403, "Only the owner can stop the import.")
		return
	}
	p.mu.Lock()
	if p.dJob != nil && p.dJob.cancel != nil {
		p.dJob.cancel()
	}
	p.mu.Unlock()
	writeJSON(w, 200, map[string]any{})
}

// discordBot: the "add the bot to your Discord server" link for a token (no request to Discord).
func (p *Panel) discordBot(w http.ResponseWriter, r *http.Request, s session) {
	var req discordReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	id := discordimport.BotID(strings.TrimPrefix(strings.TrimSpace(req.Token), "Bot "))
	if id == "" {
		writeJSON(w, 200, map[string]any{"link": ""})
		return
	}
	// permissions=0: reading channels, roles and emoji needs no extra permission, only membership.
	writeJSON(w, 200, map[string]any{"link": "https://discord.com/oauth2/authorize?client_id=" + id + "&scope=bot&permissions=0"})
}
