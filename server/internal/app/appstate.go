package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"decibel/internal/apps"
	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/preview"
	"decibel/internal/proto"
)

// Live app state (docs/superpowers/specs/2026-11-26-official-apps-bots-design.md, block 1) and voice
// activities (block 2). An app instance is an app channel ("channel:<id>", saved, survives restarts) or an
// activity in a voice room ("voice:<id>:<started>", memory only, gone when the activity stops or the room
// empties). Its state is one small JSON object changed with merge patches (RFC 7386) and a revision number;
// every change goes to everyone viewing that instance as 'app.state'.

type appState struct {
	doc  map[string]any
	rev  int64
	at   int64
	hits map[string][]int64 // member token -> recent change times (rate limit)
}

// voiceAct is the app running in a voice room.
type voiceAct struct {
	App       string `json:"app"`
	Name      string `json:"name"`
	By        string `json:"by"`
	StartedAt int64  `json:"started_at"`
}

const (
	stateBurst  = 20               // changes per member per instance...
	stateWindow = 10 * time.Second // ...in this window
)

func (a *App) registerAppState() {
	a.Hub.Register("app.state.get", a.appStateGet)
	a.Hub.Register("app.state.set", a.appStateSet)
	a.Hub.Register("voice.activity.start", a.activityStart)
	a.Hub.Register("voice.activity.stop", a.activityStop)
	a.Hub.Register("apps.activities", a.appsActivities)
	a.Hub.Register("app.preview", a.appPreview)
	a.Hub.Register("app.info", a.appInfo)
}

type appInst struct {
	key     string
	channel int64
	voice   bool
	m       *apps.Manifest
}

// appInstance checks the caller may use the app instance in a channel (an app channel, or the activity in
// the voice room they are in).
func (a *App) appInstance(s *hub.Session, channelID int64, voice bool) (*appInst, error) {
	if !voice {
		ch, m, err := a.appChannel(s, channelID)
		if err != nil {
			return nil, err
		}
		return &appInst{key: fmt.Sprintf("channel:%d", ch.ID), channel: ch.ID, m: m}, nil
	}
	if a.Voice == nil || a.Voice.Channel(ident.AccountToken(s.Key())) != channelID {
		return nil, proto.Err("forbidden", "join the voice room first")
	}
	a.appMu.Lock()
	act := a.voiceActs[channelID]
	a.appMu.Unlock()
	if act == nil {
		return nil, proto.Err("not_found", "no activity is running here")
	}
	m := a.Apps.Get(act.App)
	if m == nil {
		return nil, proto.Err("not_found", "this app was removed from the server")
	}
	return &appInst{key: fmt.Sprintf("voice:%d:%d", channelID, act.StartedAt), channel: channelID, voice: true, m: m}, nil
}

// stateLocked returns the instance's state, loading a saved one; callers hold appMu.
func (a *App) stateLocked(in *appInst) *appState {
	if a.appStates == nil {
		a.appStates = map[string]*appState{}
	}
	st := a.appStates[in.key]
	if st != nil {
		return st
	}
	st = &appState{doc: map[string]any{}, hits: map[string][]int64{}}
	if !in.voice {
		if doc, rev, at, ok := a.Store.AppState(in.key); ok {
			json.Unmarshal([]byte(doc), &st.doc)
			st.rev, st.at = rev, at
		}
	}
	a.appStates[in.key] = st
	return st
}

func (a *App) appStateGet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
		Voice     bool  `json:"voice"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	if in.m.StateMax() == 0 {
		return nil, proto.Err("forbidden", "this app keeps no shared state (manifest \"state\")")
	}
	a.appMu.Lock()
	st := a.stateLocked(in)
	out := map[string]any{"state": st.doc, "rev": st.rev, "at": st.at, "now": time.Now().UnixMilli()}
	b, _ := json.Marshal(out) // copy while locked
	a.appMu.Unlock()
	return json.RawMessage(b), nil
}

func (a *App) appStateSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64           `json:"channel_id"`
		Voice     bool            `json:"voice"`
		Patch     json.RawMessage `json:"patch"`
		Rev       *int64          `json:"rev"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	max := in.m.StateMax()
	if max == 0 {
		return nil, proto.Err("forbidden", "this app keeps no shared state (manifest \"state\")")
	}
	if !in.voice {
		if err := a.need(s.Key(), in.channel, perm.SEND); err != nil {
			return nil, err
		}
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	var patch map[string]any
	if len(req.Patch) > max || json.Unmarshal(req.Patch, &patch) != nil || patch == nil {
		return nil, proto.Err("bad_request", "patch must be a JSON object")
	}
	tok := ident.AccountToken(s.Key())
	now := time.Now().UnixMilli()

	a.appMu.Lock()
	st := a.stateLocked(in)
	recent := st.hits[tok][:0]
	for _, t := range st.hits[tok] {
		if now-t < stateWindow.Milliseconds() {
			recent = append(recent, t)
		}
	}
	st.hits[tok] = recent
	if len(recent) >= stateBurst {
		a.appMu.Unlock()
		return nil, proto.Err("rate_limited", "too many changes, slow down a little")
	}
	if req.Rev != nil && *req.Rev != st.rev {
		a.appMu.Unlock()
		return nil, proto.Err("conflict", "someone changed it first; get the state again")
	}
	next := mergePatch(cloneJSON(st.doc), patch)
	b, _ := json.Marshal(next)
	if len(b) > max {
		a.appMu.Unlock()
		return nil, proto.Err("too_large", fmt.Sprintf("app state is limited to %d bytes", max))
	}
	st.doc, st.rev, st.at = next, st.rev+1, now
	st.hits[tok] = append(st.hits[tok], now)
	rev := st.rev
	a.appMu.Unlock()

	if !in.voice {
		if err := a.Store.SetAppState(in.key, string(b), rev, now); err != nil {
			return nil, err
		}
	}
	push := map[string]any{"channel_id": in.channel, "voice": in.voice, "state": json.RawMessage(b), "rev": rev, "by": tok, "at": now}
	if in.voice {
		a.sendVoiceRoom(in.channel, "app.state", push)
	} else {
		a.Hub.Broadcast(in.channel, "app.state", push)
	}
	return map[string]any{"state": json.RawMessage(b), "rev": rev, "at": now}, nil
}

// sendVoiceRoom sends an event to every session of the people in a voice room.
func (a *App) sendVoiceRoom(channel int64, t string, d any) {
	if a.Voice == nil {
		return
	}
	in := map[string]bool{}
	for _, p := range a.Voice.Participants(channel) {
		in[p.Token] = true
	}
	for _, s := range a.Hub.Sessions() {
		if in[ident.AccountToken(s.Key())] {
			s.Send(t, d)
		}
	}
}

// mergePatch applies an RFC 7386 JSON merge patch (null deletes a key, objects merge, the rest replaces).
func mergePatch(doc map[string]any, patch map[string]any) map[string]any {
	for k, v := range patch {
		if v == nil {
			delete(doc, k)
			continue
		}
		if pv, ok := v.(map[string]any); ok {
			dv, _ := doc[k].(map[string]any)
			if dv == nil {
				dv = map[string]any{}
			}
			doc[k] = mergePatch(dv, pv)
			continue
		}
		doc[k] = v
	}
	return doc
}

func cloneJSON(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	out := map[string]any{}
	json.Unmarshal(b, &out)
	return out
}

// ---- voice activities ----

func (a *App) appsActivities(s *hub.Session, _ json.RawMessage) (any, error) {
	out := []any{}
	for _, m := range a.Apps.List() {
		if m.In("voice") {
			out = append(out, m.Public())
		}
	}
	return map[string]any{"apps": out}, nil
}

func (a *App) activityStart(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		App       string `json:"app"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.voiceOn(); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	if a.Voice.Channel(tok) != req.ChannelID {
		return nil, proto.Err("forbidden", "join the voice room first")
	}
	if err := a.need(s.Key(), req.ChannelID, perm.CONNECT|perm.START_ACTIVITY); err != nil {
		return nil, err
	}
	m := a.Apps.Get(req.App)
	if m == nil || !m.In("voice") {
		return nil, proto.Err("not_found", "no such activity on this server")
	}
	act := &voiceAct{App: m.ID, Name: m.Name, By: tok, StartedAt: time.Now().UnixMilli()}
	a.appMu.Lock()
	if a.voiceActs == nil {
		a.voiceActs = map[int64]*voiceAct{}
	}
	if old := a.voiceActs[req.ChannelID]; old != nil && old.StartedAt >= act.StartedAt {
		act.StartedAt = old.StartedAt + 1 // a fresh instance key even within the same millisecond
	}
	a.dropVoiceStatesLocked(req.ChannelID)
	a.voiceActs[req.ChannelID] = act
	a.appMu.Unlock()
	a.voiceChanged(req.ChannelID)
	return act, nil
}

func (a *App) activityStop(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	if a.Voice == nil || a.Voice.Channel(tok) != req.ChannelID {
		if err := a.need(s.Key(), req.ChannelID, perm.MOVE_MEMBERS); err != nil {
			return nil, proto.Err("forbidden", "join the voice room first")
		}
	} else if err := a.need(s.Key(), req.ChannelID, perm.START_ACTIVITY); err != nil {
		return nil, err
	}
	a.appMu.Lock()
	had := a.voiceActs[req.ChannelID] != nil
	delete(a.voiceActs, req.ChannelID)
	a.dropVoiceStatesLocked(req.ChannelID)
	a.appMu.Unlock()
	if had {
		a.voiceChanged(req.ChannelID)
	}
	return nil, nil
}

func (a *App) dropVoiceStatesLocked(channel int64) {
	pre := fmt.Sprintf("voice:%d:", channel)
	dropVoiceLogs(pre)
	for k := range a.appStates {
		if strings.HasPrefix(k, pre) {
			delete(a.appStates, k)
		}
	}
}

// voiceActivity returns the activity running in a voice room (nil when none).
func (a *App) voiceActivity(channel int64) *voiceAct {
	a.appMu.Lock()
	defer a.appMu.Unlock()
	if act := a.voiceActs[channel]; act != nil {
		c := *act
		return &c
	}
	return nil
}

// voiceRoomEmptied ends the room's activity once the last person left.
func (a *App) voiceRoomEmptied(channel int64) {
	a.appMu.Lock()
	delete(a.voiceActs, channel)
	a.dropVoiceStatesLocked(channel)
	a.appMu.Unlock()
}

// voiceActivities lists running activities (welcome).
func (a *App) voiceActivities() map[int64]*voiceAct {
	a.appMu.Lock()
	defer a.appMu.Unlock()
	out := map[int64]*voiceAct{}
	for ch, act := range a.voiceActs {
		c := *act
		out[ch] = &c
	}
	return out
}

// voiceChanged pushes a room's participants and activity (the same event as a participant change).
func (a *App) voiceChanged(ch int64) {
	if a.Voice == nil {
		return
	}
	ps := a.Voice.Participants(ch)
	if len(ps) == 0 {
		a.voiceRoomEmptied(ch)
	}
	a.Hub.Broadcast(ch, "voice.update", map[string]any{"channel_id": ch, "participants": ps, "activity": a.voiceActivity(ch)})
}

// appPreview looks up a YouTube link for an app that may play YouTube (title, channel, id, start), fetched
// and cached by the server like link previews, so viewers' addresses don't reach YouTube for titles.
func (a *App) appPreview(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		Voice     bool   `json:"voice"`
		URL       string `json:"url"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	if !in.m.CanEmbed("youtube") {
		return nil, proto.Err("forbidden", "this app can't play YouTube (manifest \"embeds\")")
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || preview.YouTubeID(u) == "" {
		return nil, proto.Err("bad_request", "that's not a YouTube video link")
	}
	if !previewLimit.allow("p:" + string(s.Key())) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "too many links at once", RetryMs: 10000}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	p, err := a.Previews.Get(ctx, u.String())
	if err != nil || p.Video == nil {
		return nil, proto.Err("not_found", "YouTube didn't know that video (private or removed?)")
	}
	return map[string]any{"provider": "youtube", "id": p.Video.ID, "start": p.Video.Start, "title": p.Title, "author": p.Description, "image": p.Image}, nil
}

// appInfo tells the client what an app instance may do (the bridge gates player.* on embeds).
func (a *App) appInfo(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
		Voice     bool  `json:"voice"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	out := in.m.Public()
	out["state"] = in.m.StateMax() > 0
	return out, nil
}
