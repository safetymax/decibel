package app

import (
	"encoding/json"
	"os"
	"time"
	"fmt"
	"strings"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/sound"
)

// Soundboard: short checked clips (internal/sound). Playing sends a small "sound.played" note to the
// people in that voice channel; each listener's app plays the clip itself, at their own volume or not
// at all. The server never mixes sounds into anyone's voice.

const maxSounds = 60

func (a *App) registerSounds() {
	h := a.Hub
	h.Register("sound.create", a.soundCreate)
	h.Register("sound.delete", a.soundDelete)
	h.Register("sound.play", a.soundPlay)
}

func (a *App) soundboardOn() error {
	if a.Voice == nil || !a.C().Voice.Enabled || !a.C().Voice.Soundboard {
		return proto.Err("soundboard_off", "the soundboard is turned off on this server")
	}
	return nil
}

func (a *App) pushSounds() {
	list, _ := a.Store.Sounds()
	a.Hub.BroadcastAll("sounds.update", map[string]any{"sounds": list})
}

func (a *App) soundCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Name string `json:"name"`
		Hash string `json:"hash"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.ContainsAny(name, "\n\r\t") {
		return nil, proto.Err("bad_name", "a sound needs a name of 1 to 32 characters")
	}
	list, _ := a.Store.Sounds()
	if len(list) >= maxSounds {
		return nil, proto.Err("too_many", fmt.Sprintf("a server can have up to %d sounds", maxSounds))
	}
	for _, x := range list {
		if strings.EqualFold(x.Name, name) {
			return nil, proto.Err("exists", "a sound with that name exists")
		}
	}
	f := a.Store.File(req.Hash)
	if f == nil {
		return nil, proto.Err("bad_sound", "upload the sound first (kind=sound)")
	}
	data, err := os.ReadFile(a.Files.Path(req.Hash))
	if err != nil {
		return nil, proto.Err("bad_sound", "the uploaded sound is missing")
	}
	info, err := sound.Check(data)
	if err != nil {
		return nil, proto.Err("bad_sound", err.Error())
	}
	id, err := a.Store.CreateSound(name, req.Hash, info.DurationMs, s.Key())
	if err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "sound.create", name, "")
	a.pushSounds()
	return map[string]any{"id": id}, nil
}

func (a *App) soundDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	x := a.Store.SoundByID(req.ID)
	if x == nil {
		return nil, proto.Err("not_found", "no such sound")
	}
	if _, err := a.Store.DeleteSound(req.ID); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "sound.delete", x.Name, "")
	a.pushSounds()
	return nil, nil
}

func (a *App) soundPlay(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.soundboardOn(); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	ch := a.Voice.Channel(tok)
	if ch == 0 {
		return nil, proto.Err("not_in_voice", "join a voice channel to play sounds")
	}
	if a.Perms(s.Key(), ch)&perm.SPEAK == 0 {
		return nil, proto.Err("forbidden", "you can't speak in this voice channel")
	}
	var people []string
	for _, p := range a.Voice.All()[ch] {
		if p.Token == tok && (p.ServerMuted || p.Muted) {
			return nil, proto.Err("muted", "unmute yourself to play sounds")
		}
		people = append(people, p.Token)
	}
	x := a.Store.SoundByID(req.ID)
	if x == nil {
		return nil, proto.Err("not_found", "no such sound")
	}
	// One sound every 3 seconds per person, and at most one per second in a channel (no bursts).
	if wait := a.soundGap("sound:"+tok, 3*time.Second); wait > 0 {
		return nil, &proto.Error{Code: "rate_limited", Msg: "Wait a moment before the next sound.", RetryMs: wait.Milliseconds()}
	}
	if wait := a.soundGap(fmt.Sprintf("sound-ch:%d", ch), time.Second); wait > 0 {
		return nil, &proto.Error{Code: "rate_limited", Msg: "Someone just played a sound.", RetryMs: wait.Milliseconds()}
	}
	note := map[string]any{"channel_id": ch, "id": x.ID, "hash": x.Hash, "name": x.Name, "by": tok}
	for _, t := range people {
		k, err := ident.ParseAccountToken(t)
		if err != nil {
			continue
		}
		for _, ss := range a.Hub.SessionsFor(k) {
			ss.Send("sound.played", note)
		}
	}
	return nil, nil
}

// soundGap returns how long to wait before key may play again (0 = go, and records now).
func (a *App) soundGap(key string, gap time.Duration) time.Duration {
	a.slowMu.Lock()
	defer a.slowMu.Unlock()
	if last, ok := a.lastSent[key]; ok {
		if wait := gap - time.Since(last); wait > 0 {
			return wait
		}
	}
	a.lastSent[key] = time.Now()
	return 0
}
