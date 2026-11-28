package app

// Stage channels: a voice channel with stage on. Speakers are heard, the audience only listens (the
// SFU drops a listener's audio). Stage moderators = people with Mute members in that channel: they
// start as speakers and can invite listeners up or move speakers back. Listeners can raise a hand;
// speakers can step down themselves.

import (
	"encoding/json"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

func (a *App) registerStage() {
	a.Hub.Register("stage.hand", a.stageHand)
	a.Hub.Register("stage.speaker", a.stageSpeaker)
}

func (a *App) stageOf(tok string) (*store.Channel, error) {
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	id := a.Voice.Channel(tok)
	ch, err := a.Store.Channel(id)
	if id == 0 || err != nil || !ch.Stage {
		return nil, proto.Err("not_found", "not on a stage")
	}
	return ch, nil
}

func (a *App) stageHand(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Up bool `json:"up"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	if _, err := a.stageOf(tok); err != nil {
		return nil, err
	}
	if err := a.Voice.SetStage(tok, nil, &req.Up); err != nil {
		return nil, proto.Err("not_in_voice", err.Error())
	}
	return nil, nil
}

func (a *App) stageSpeaker(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token string `json:"token"`
		On    bool   `json:"on"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	me := ident.AccountToken(s.Key())
	ch, err := a.stageOf(me)
	if err != nil {
		return nil, err
	}
	if a.Voice.Channel(req.Token) != ch.ID {
		return nil, proto.Err("not_in_voice", "they are not on this stage")
	}
	// anyone may step down; inviting up or moving others needs Mute members here
	if !(req.Token == me && !req.On) {
		if err := a.need(s.Key(), ch.ID, perm.MUTE_MEMBERS); err != nil {
			return nil, err
		}
	}
	listener := !req.On
	if err := a.Voice.SetStage(req.Token, &listener, nil); err != nil {
		return nil, proto.Err("not_in_voice", err.Error())
	}
	if req.Token != me {
		a.Store.Audit(s.Key(), "stage.speaker", req.Token, map[bool]string{true: "invited up", false: "moved to audience"}[req.On])
	}
	return nil, nil
}

// applyStage updates everyone in a channel whose stage switch changed.
func (a *App) applyStage(ch store.Channel) {
	if a.Voice == nil {
		return
	}
	for _, p := range a.Voice.Participants(ch.ID) {
		k, err := tokenKey(p.Token)
		if err != nil {
			continue
		}
		listener := ch.Stage && a.Perms(k, ch.ID)&perm.MUTE_MEMBERS == 0
		no := false
		a.Voice.SetStage(p.Token, &listener, &no)
	}
}
