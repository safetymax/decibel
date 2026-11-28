package app

import (
	"crypto/ed25519"
	"encoding/json"
	"log"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/voice"
)

// EnableVoice starts the voice relay. Without it, voice requests answer "voice_off".
func (a *App) EnableVoice(o voice.Options) error {
	v, err := voice.New(o)
	if err != nil {
		return err
	}
	v.Bitrate = func(ch int64) int {
		if c, err := a.Store.Channel(ch); err == nil && c.BitrateKbps > 0 {
			return c.BitrateKbps
		}
		return a.C().Voice.DefaultBitrateKbps
	}
	v.ShareKbps = func() int { return a.C().Voice.MaxShareKbps }
	v.OnChange = a.voiceChanged
	v.OnSpeaking = func(ch int64, tok string, on bool) {
		a.Hub.Broadcast(ch, "voice.speaking", map[string]any{"channel_id": ch, "token": tok, "speaking": on})
	}
	v.OnLeave = func(ch int64, tok string, sink voice.Sink, reason string) {
		if reason != "left" && sink != nil {
			sink.Send("voice.ended", map[string]any{"channel_id": ch, "reason": reason})
		}
	}
	a.Voice = v
	return nil
}

func (a *App) registerVoice() {
	h := a.Hub
	h.Register("voice.join", a.voiceJoin)
	h.Register("voice.answer", a.voiceAnswer)
	h.Register("voice.leave", a.voiceLeave)
	h.Register("voice.self", a.voiceSelf)
	h.Register("voice.net", a.voiceNet)
	h.Register("voice.resume", a.voiceResume)
	h.Register("voice.mod", a.voiceMod)
	h.Register("voice.stats", a.voiceStats)
	a.registerScreen()
}

func (a *App) voiceOn() error {
	if a.Voice == nil || !a.C().Voice.Enabled {
		return proto.Err("voice_off", "voice is turned off on this server")
	}
	return nil
}

func (a *App) voiceJoin(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
		Muted     bool  `json:"muted"`
		Deafened  bool  `json:"deafened"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	ch, err := a.Store.Channel(req.ChannelID)
	if err != nil || ch.Kind != "voice" {
		return nil, proto.Err("not_found", "no such voice channel")
	}
	if err := a.need(s.Key(), ch.ID, perm.VIEW|perm.CONNECT); err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	p := a.Perms(s.Key(), ch.ID)
	if ch.UserLimit > 0 && a.Voice.Channel(tok) != ch.ID && a.Voice.Count(ch.ID) >= ch.UserLimit && p&perm.MOVE_MEMBERS == 0 {
		return nil, proto.Err("full", "this voice channel is full")
	}
	offer, err := a.Voice.Join(ch.ID, tok, s, req.Muted, req.Deafened)
	if err != nil {
		log.Printf("voice join: %v", err)
		return nil, proto.Err("internal", "could not start voice")
	}
	if p&perm.SPEAK == 0 {
		yes := true
		a.Voice.SetServer(tok, &yes, nil)
	}
	// stage: the audience listens; stage moderators (mute rights here) speak. Off elsewhere.
	if ch.Stage { // a join starts with fresh state, so only stages need setting
		listener := p&perm.MUTE_MEMBERS == 0
		no := false
		a.Voice.SetStage(tok, &listener, &no)
	}
	return map[string]any{"channel_id": ch.ID, "sdp": offer, "bitrate_kbps": a.Voice.Bitrate(ch.ID)}, nil
}

func (a *App) voiceAnswer(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		SDP string `json:"sdp"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	if len(req.SDP) > 64<<10 {
		return nil, proto.Err("bad_request", "answer too large")
	}
	if err := a.Voice.Answer(ident.AccountToken(s.Key()), req.SDP); err != nil {
		return nil, proto.Err("bad_request", err.Error())
	}
	return nil, nil
}

func (a *App) voiceLeave(s *hub.Session, d json.RawMessage) (any, error) {
	if a.Voice != nil {
		a.Voice.Leave(ident.AccountToken(s.Key()), "left")
	}
	return nil, nil
}

func (a *App) voiceSelf(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Muted    bool `json:"muted"`
		Deafened bool `json:"deafened"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	if err := a.Voice.SetSelf(ident.AccountToken(s.Key()), req.Muted, req.Deafened); err != nil {
		return nil, proto.Err("not_in_voice", "you are not in a voice channel")
	}
	return nil, nil
}

// voiceNet: the client's own connection quality bucket ("good", "weak", "bad"), shown to the room.
func (a *App) voiceNet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Net string `json:"net"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	net := req.Net
	switch net {
	case "good":
		net = ""
	case "weak", "bad":
	default:
		return nil, proto.Err("bad_request", "net must be good, weak or bad")
	}
	if err := a.Voice.SetNet(ident.AccountToken(s.Key()), net); err != nil {
		return nil, proto.Err("not_in_voice", "you are not in a voice channel")
	}
	return nil, nil
}

// voiceResume: after a reconnect within the grace period, the voice connection moves to the new session.
func (a *App) voiceResume(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	return map[string]any{"resumed": a.Voice.Adopt(tok, s), "channel_id": a.Voice.Channel(tok)}, nil
}

func (a *App) voiceMod(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token     string `json:"token"`
		Action    string `json:"action"` // mute, unmute, deafen, undeafen, move, disconnect
		ChannelID int64  `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	target, err := tokenKey(req.Token)
	if err != nil {
		return nil, err
	}
	cur := a.Voice.Channel(req.Token)
	if cur == 0 {
		return nil, proto.Err("not_in_voice", "they are not in a voice channel")
	}
	bit := map[string]uint64{"mute": perm.MUTE_MEMBERS, "unmute": perm.MUTE_MEMBERS, "deafen": perm.DEAFEN_MEMBERS,
		"undeafen": perm.DEAFEN_MEMBERS, "move": perm.MOVE_MEMBERS, "disconnect": perm.MOVE_MEMBERS}[req.Action]
	if bit == 0 {
		return nil, proto.Err("bad_request", "unknown action")
	}
	if err := a.need(s.Key(), cur, bit); err != nil {
		return nil, err
	}
	if !a.outranks(s.Key(), target) && !(req.Action == "move" && string(s.Key()) == string(target)) {
		return nil, proto.Err("forbidden", "you can't do that to this member")
	}
	yes, no := true, false
	switch req.Action {
	case "mute":
		a.Voice.SetServer(req.Token, &yes, nil)
	case "unmute":
		a.Voice.SetServer(req.Token, &no, nil)
	case "deafen":
		a.Voice.SetServer(req.Token, nil, &yes)
	case "undeafen":
		a.Voice.SetServer(req.Token, nil, &no)
	case "disconnect":
		a.Voice.Leave(req.Token, "disconnected")
	case "move":
		ch, err := a.Store.Channel(req.ChannelID)
		if err != nil || ch.Kind != "voice" || ch.ID == cur {
			return nil, proto.Err("not_found", "no such voice channel")
		}
		if err := a.need(s.Key(), ch.ID, perm.MOVE_MEMBERS); err != nil {
			return nil, err
		}
		if a.Perms(target, ch.ID)&(perm.VIEW|perm.CONNECT) != perm.VIEW|perm.CONNECT {
			return nil, proto.Err("forbidden", "they can't join that channel")
		}
		a.Voice.Leave(req.Token, "moved")
		for _, sess := range a.Hub.SessionsFor(target) {
			sess.Send("voice.move", map[string]any{"channel_id": ch.ID})
		}
	}
	a.Store.Audit(s.Key(), "voice."+req.Action, req.Token, "")
	return nil, nil
}

func (a *App) voiceStats(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	return map[string]any{"peers": a.Voice.Stats()}, nil
}

// voiceKick removes an account from voice (kick, ban, timeout, lost permission).
func (a *App) voiceKick(k ed25519.PublicKey, reason string) {
	if a.Voice != nil {
		a.Voice.Leave(ident.AccountToken(k), reason)
	}
}

// voiceSweep drops participants who can no longer connect (after role or override changes).
func (a *App) voiceSweep() {
	if a.Voice == nil {
		return
	}
	for ch, ps := range a.Voice.All() {
		c, err := a.Store.Channel(ch)
		for _, p := range ps {
			k, kerr := ident.ParseAccountToken(p.Token)
			if kerr != nil {
				continue
			}
			if err != nil || c.Kind != "voice" || a.Perms(k, ch)&(perm.VIEW|perm.CONNECT) != perm.VIEW|perm.CONNECT {
				a.Voice.Leave(p.Token, "forbidden")
			} else if p.Sharing && (a.Perms(k, ch)&perm.STREAM == 0 || !a.C().Voice.ScreenShare) {
				a.Voice.ScreenStop(p.Token)
			}
		}
	}
}

func (a *App) voiceWelcome() map[int64][]voice.Participant {
	if a.Voice == nil {
		return map[int64][]voice.Participant{}
	}
	return a.Voice.All()
}
