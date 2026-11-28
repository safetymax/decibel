package app

import (
	"encoding/json"
	"errors"
	"log"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/voice"
)

// Screen share (M2b): see internal/voice/screen.go. Only people in a voice channel share or
// watch, only streams of their own channel; sharing needs STREAM, watching needs CONNECT.

func (a *App) registerScreen() {
	h := a.Hub
	h.Register("voice.screen.start", a.screenStart)
	h.Register("voice.screen.answer", a.screenAnswer)
	h.Register("voice.screen.stop", a.screenStop)
	h.Register("voice.screen.watch", a.screenWatch)
	h.Register("voice.screen.unwatch", a.screenUnwatch)
	h.Register("voice.screen.stats", a.screenStats)
}

func (a *App) screenOn() error {
	if err := a.voiceOn(); err != nil {
		return err
	}
	if !a.C().Voice.ScreenShare {
		return proto.Err("screen_off", "screen sharing is turned off on this server")
	}
	return nil
}

func screenErr(err error) error {
	switch {
	case errors.Is(err, voice.ErrNotInVoice):
		return proto.Err("not_in_voice", "join a voice channel first")
	case errors.Is(err, voice.ErrNotSharing):
		return proto.Err("not_sharing", "they are not sharing their screen")
	case errors.Is(err, voice.ErrOtherChannel):
		return proto.Err("forbidden", "you can only watch streams in your voice channel")
	case errors.Is(err, voice.ErrBadQuality):
		return proto.Err("bad_request", "quality must be 720p30, 1080p30 or 1080p60")
	}
	return proto.Err("bad_request", err.Error())
}

func (a *App) screenStart(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Quality string `json:"quality"`
		Audio   bool   `json:"audio"` // also share the sound (app or system audio)
		Clips   bool   `json:"clips"` // watchers may save clips of this share
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.screenOn(); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	ch := a.Voice.Channel(tok)
	if ch == 0 {
		return nil, screenErr(voice.ErrNotInVoice)
	}
	if err := a.need(s.Key(), ch, perm.STREAM); err != nil {
		return nil, err
	}
	n := 0
	for _, p := range a.Voice.Participants(ch) {
		if p.Sharing && p.Token != tok {
			n++
		}
	}
	if n >= a.C().Voice.MaxStreams {
		return nil, proto.Err("full", "too many people are sharing in this channel right now")
	}
	offer, err := a.Voice.ScreenStartWith(tok, req.Quality, req.Audio)
	if err != nil {
		if !errors.Is(err, voice.ErrBadQuality) && !errors.Is(err, voice.ErrNotInVoice) {
			log.Printf("screen start: %v", err)
		}
		return nil, screenErr(err)
	}
	if req.Clips {
		a.Voice.SetClips(tok, &req.Clips, nil)
	}
	return map[string]any{"sdp": offer, "max_kbps": a.C().Voice.MaxShareKbps}, nil
}

func (a *App) screenAnswer(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Kind string `json:"kind"`
		SDP  string `json:"sdp"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.screenOn(); err != nil {
		return nil, err
	}
	if len(req.SDP) > 64<<10 {
		return nil, proto.Err("bad_request", "answer too large")
	}
	if err := a.Voice.ScreenAnswer(ident.AccountToken(s.Key()), req.Kind, req.SDP); err != nil {
		return nil, screenErr(err)
	}
	return nil, nil
}

func (a *App) screenStop(s *hub.Session, d json.RawMessage) (any, error) {
	if a.Voice != nil {
		a.Voice.ScreenStop(ident.AccountToken(s.Key()))
	}
	return nil, nil
}

func (a *App) screenWatch(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token string `json:"token"`
		Audio bool   `json:"audio"` // this app can play shared sound
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.screenOn(); err != nil {
		return nil, err
	}
	if err := a.Voice.ScreenWatchWith(ident.AccountToken(s.Key()), req.Token, req.Audio); err != nil {
		return nil, screenErr(err)
	}
	return nil, nil
}

func (a *App) screenUnwatch(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token string `json:"token"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if a.Voice != nil {
		a.Voice.ScreenUnwatch(ident.AccountToken(s.Key()), req.Token)
	}
	return nil, nil
}

func (a *App) screenStats(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	return map[string]any{"shares": a.Voice.ScreenStats()}, nil
}
