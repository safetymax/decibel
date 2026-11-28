package app

// Clips (docs/research/2026-11-26-clips-design.md): recorded and saved on the clipper's own device;
// the server only relays consent flags and a note that someone saved a clip (no media, no storage).

import (
	"encoding/json"
	"time"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/proto"
)

func (a *App) registerClips() {
	a.Hub.Register("voice.clips", a.voiceClips)
	a.Hub.Register("clip.saved", a.clipSaved)
}

// voiceClips: may my voice be in other people's voice clips?
func (a *App) voiceClips(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Allow bool `json:"allow"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	if err := a.Voice.SetClips(ident.AccountToken(s.Key()), nil, &req.Allow); err != nil {
		return nil, proto.Err("not_in_voice", "you are not in a voice channel")
	}
	return nil, nil
}

// clipSaved tells the voice channel that someone saved a clip (transparency). Screen clips only of
// shares that allow them.
func (a *App) clipSaved(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Kind string `json:"kind"` // "screen" | "voice"
		Of   string `json:"of"`   // screen: whose share
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	me := ident.AccountToken(s.Key())
	ch := a.Voice.Channel(me)
	if ch == 0 {
		return nil, proto.Err("not_in_voice", "you are not in a voice channel")
	}
	if ok, retry := a.Limiter.Allow("clip|"+me, 0.1); !ok {
		return nil, &proto.Error{Code: "rate_limited", Msg: "slow down with clips", RetryMs: retry}
	}
	switch req.Kind {
	case "screen":
		allowed := false
		for _, p := range a.Voice.Participants(ch) {
			if p.Token == req.Of && p.Sharing && p.ShareClips {
				allowed = true
			}
		}
		if !allowed {
			return nil, proto.Err("forbidden", "this share doesn't allow clips")
		}
	case "voice":
		req.Of = ""
	default:
		return nil, proto.Err("bad_request", "kind must be screen or voice")
	}
	for _, p := range a.Voice.Participants(ch) {
		k, err := tokenKey(p.Token)
		if err != nil {
			continue
		}
		for _, ss := range a.Hub.SessionsFor(k) {
			ss.Send("clip.saved", map[string]any{"by": me, "kind": req.Kind, "of": req.Of, "at": time.Now().UnixMilli()})
		}
	}
	return nil, nil
}
