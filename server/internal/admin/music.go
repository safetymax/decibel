package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// MusicBot is what the panel needs from the built-in music bot (internal/musicbot.Manager).
type MusicBot interface {
	Status() map[string]any
	UpdateYTDLP(ctx context.Context) error
}

func (p *Panel) musicStatus(w http.ResponseWriter, r *http.Request, s session) {
	c := p.A.C()
	out := map[string]any{"enabled": c.MusicBot.Enabled, "name": c.MusicBot.Name, "available": p.Music != nil, "voice": c.Voice.Enabled}
	if p.Music != nil {
		for k, v := range p.Music.Status() {
			out[k] = v
		}
	}
	writeJSON(w, 200, out)
}

func (p *Panel) musicSet(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Enabled *bool   `json:"enabled"`
		Name    *string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	patch := map[string]any{}
	if req.Enabled != nil {
		patch["enabled"] = *req.Enabled
	}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || utf8.RuneCountInString(n) > 32 {
			jsonErr(w, 400, "The name needs 1 to 32 characters.")
			return
		}
		patch["name"] = n
	}
	if _, err := p.A.PatchConfig(p.actor(s), p.owner(s), map[string]any{"musicbot": patch}, nil); err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) musicUpdate(w http.ResponseWriter, r *http.Request, s session) {
	if p.Music == nil {
		jsonErr(w, 501, "The music bot isn't part of this server build.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	if err := p.Music.UpdateYTDLP(ctx); err != nil {
		jsonErr(w, 502, "Updating yt-dlp didn't work: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) helperStatus(w http.ResponseWriter, r *http.Request, s session) {
	c := p.A.C()
	out := map[string]any{"enabled": c.HelperBot.Enabled, "name": c.HelperBot.Name, "available": p.Helper != nil}
	if p.Helper != nil {
		for k, v := range p.Helper.Status() {
			out[k] = v
		}
	}
	writeJSON(w, 200, out)
}

func (p *Panel) helperSet(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Enabled *bool   `json:"enabled"`
		Name    *string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	patch := map[string]any{}
	if req.Enabled != nil {
		patch["enabled"] = *req.Enabled
	}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || utf8.RuneCountInString(n) > 32 {
			jsonErr(w, 400, "The name needs 1 to 32 characters.")
			return
		}
		patch["name"] = n
	}
	if _, err := p.A.PatchConfig(p.actor(s), p.owner(s), map[string]any{"helperbot": patch}, nil); err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
