package app

import (
	"crypto/ed25519"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Viewers, signals and logs for apps (docs/superpowers/specs/2026-11-26-board-sketch-helper-design.md).
// Viewers: the sessions that have an app instance open right now (the client says so with app.open /
// app.close). Signals: small JSON relayed to the other viewers, never stored. Log: append-only entries per
// instance (saved for app channels, memory for voice activities).

const (
	maxSignalBytes = 4096
	signalBurst    = 60
	signalWindow   = 2 * time.Second
	maxLogEntry    = 4096
	maxLogBytes    = 4 << 20
)

type liveState struct {
	mu      sync.Mutex
	viewers map[string]map[*hub.Session]int64 // instance -> session -> channel (for pushes)
	sigHits map[string][]int64                // instance|member -> recent signal times
	vlog    map[string][]memLog               // voice instances' logs
	vlogID  int64
}

type memLog struct {
	id     int64
	author ed25519.PublicKey
	doc    string
	at     int64
}

var live = &liveState{viewers: map[string]map[*hub.Session]int64{}, sigHits: map[string][]int64{}, vlog: map[string][]memLog{}}

func (a *App) registerAppLive() {
	h := a.Hub
	h.Register("app.open", a.appOpen)
	h.Register("app.close", a.appClose)
	h.Register("app.signal", a.appSignal)
	h.Register("app.log.add", a.appLogAdd)
	h.Register("app.log.list", a.appLogList)
	h.Register("app.log.remove", a.appLogRemove)
	h.Register("app.log.clear", a.appLogClear)
}

type instReq struct {
	ChannelID int64 `json:"channel_id"`
	Voice     bool  `json:"voice"`
}

// viewerTokens lists who has the instance open (each member once).
func viewerTokensLocked(key string) []string {
	seen := map[string]bool{}
	out := []string{}
	for s := range live.viewers[key] {
		t := ident.AccountToken(s.Key())
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Strings(out)
	return out
}

func (a *App) pushViewers(key string, ch int64, voice bool) {
	live.mu.Lock()
	toks := viewerTokensLocked(key)
	var ss []*hub.Session
	for s := range live.viewers[key] {
		ss = append(ss, s)
	}
	live.mu.Unlock()
	for _, s := range ss {
		s.Send("app.viewers", map[string]any{"channel_id": ch, "voice": voice, "viewers": toks})
	}
}

// toViewers sends an event to the instance's viewers (except skip, if set).
func toViewers(key string, skip *hub.Session, t string, d any) {
	live.mu.Lock()
	var ss []*hub.Session
	for s := range live.viewers[key] {
		if s != skip {
			ss = append(ss, s)
		}
	}
	live.mu.Unlock()
	for _, s := range ss {
		s.Send(t, d)
	}
}

func (a *App) appOpen(s *hub.Session, d json.RawMessage) (any, error) {
	var req instReq
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	if !in.m.Live {
		return map[string]any{"viewers": []string{}}, nil // not a live app: nothing to track
	}
	live.mu.Lock()
	for k, vs := range live.viewers { // one open instance per session at a time
		if _, ok := vs[s]; ok && k != in.key {
			delete(vs, s)
			defer a.pushViewers(k, vs[s], false)
		}
	}
	if live.viewers[in.key] == nil {
		live.viewers[in.key] = map[*hub.Session]int64{}
	}
	live.viewers[in.key][s] = in.channel
	toks := viewerTokensLocked(in.key)
	live.mu.Unlock()
	a.pushViewers(in.key, in.channel, in.voice)
	return map[string]any{"viewers": toks}, nil
}

func (a *App) appClose(s *hub.Session, d json.RawMessage) (any, error) {
	var req instReq
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	a.dropViewer(s)
	return nil, nil
}

// dropViewer removes a session from every instance (closing an app, or the connection ending).
func (a *App) dropViewer(s *hub.Session) {
	type left struct {
		key string
		ch  int64
	}
	var gone []left
	live.mu.Lock()
	for k, vs := range live.viewers {
		if ch, ok := vs[s]; ok {
			delete(vs, s)
			gone = append(gone, left{k, ch})
			if len(vs) == 0 {
				delete(live.viewers, k)
			}
		}
	}
	live.mu.Unlock()
	for _, g := range gone {
		a.pushViewers(g.key, g.ch, len(g.key) > 6 && g.key[:6] == "voice:")
	}
}

func (a *App) isViewer(s *hub.Session, key string) bool {
	live.mu.Lock()
	defer live.mu.Unlock()
	_, ok := live.viewers[key][s]
	return ok
}

func (a *App) appSignal(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		instReq
		Data json.RawMessage `json:"data"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	if !in.m.Live || !a.isViewer(s, in.key) {
		return nil, proto.Err("forbidden", "open the app first (manifest \"live\": true)")
	}
	if len(req.Data) == 0 || len(req.Data) > maxSignalBytes {
		return nil, proto.Err("too_large", "a signal is at most 4096 bytes")
	}
	tok := ident.AccountToken(s.Key())
	now := time.Now().UnixMilli()
	hk := in.key + "|" + tok
	live.mu.Lock()
	recent := live.sigHits[hk][:0]
	for _, t := range live.sigHits[hk] {
		if now-t < signalWindow.Milliseconds() {
			recent = append(recent, t)
		}
	}
	if len(recent) >= signalBurst {
		live.sigHits[hk] = recent
		live.mu.Unlock()
		return nil, &proto.Error{Code: "rate_limited", Msg: "too many signals", RetryMs: 500}
	}
	live.sigHits[hk] = append(recent, now)
	live.mu.Unlock()
	toViewers(in.key, s, "app.signal", map[string]any{"channel_id": in.channel, "voice": in.voice, "data": req.Data, "by": tok})
	return nil, nil
}

// ---- log ----

func (a *App) logInstance(s *hub.Session, req instReq) (*appInst, error) {
	in, err := a.appInstance(s, req.ChannelID, req.Voice)
	if err != nil {
		return nil, err
	}
	if in.m.LogMax() == 0 {
		return nil, proto.Err("forbidden", "this app keeps no log (manifest \"log\")")
	}
	return in, nil
}

func entryView(id int64, author ed25519.PublicKey, doc string, at int64) map[string]any {
	return map[string]any{"id": id, "by": ident.AccountToken(author), "entry": json.RawMessage(doc), "at": at}
}

func (a *App) appLogAdd(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		instReq
		Entry json.RawMessage `json:"entry"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.logInstance(s, req.instReq)
	if err != nil {
		return nil, err
	}
	if !in.voice {
		if err := a.need(s.Key(), in.channel, perm.SEND); err != nil {
			return nil, err
		}
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	if len(req.Entry) == 0 || len(req.Entry) > maxLogEntry || !json.Valid(req.Entry) {
		return nil, proto.Err("bad_request", "an entry is JSON of at most 4096 bytes")
	}
	// the same rate as signals, counted separately
	if !logLimit.allowN("log:"+in.key+"|"+string(s.Key()), 120) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "slow down a little", RetryMs: 2000}
	}
	now := time.Now().UnixMilli()
	var id int64
	if in.voice {
		live.mu.Lock()
		es := live.vlog[in.key]
		total := 0
		for _, e := range es {
			total += len(e.doc)
		}
		if len(es) >= in.m.LogMax() || total+len(req.Entry) > maxLogBytes {
			live.mu.Unlock()
			return nil, proto.Err("full", "this is full; clear it to go on")
		}
		live.vlogID++
		id = live.vlogID
		live.vlog[in.key] = append(es, memLog{id: id, author: s.Key(), doc: string(req.Entry), at: now})
		live.mu.Unlock()
	} else {
		n, bytes := a.Store.AppLogStats(in.key)
		if n >= in.m.LogMax() || bytes+int64(len(req.Entry)) > maxLogBytes {
			return nil, proto.Err("full", "this is full; clear it to go on")
		}
		if id, err = a.Store.AddAppLog(in.key, s.Key(), string(req.Entry)); err != nil {
			return nil, err
		}
	}
	ev := entryView(id, s.Key(), string(req.Entry), now)
	ev["channel_id"], ev["voice"] = in.channel, in.voice
	toViewers(in.key, nil, "app.log", ev)
	return map[string]any{"id": id, "at": now}, nil
}

func (a *App) appLogList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		instReq
		After int64 `json:"after"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.logInstance(s, req.instReq)
	if err != nil {
		return nil, err
	}
	const page = 500
	out := []map[string]any{}
	if in.voice {
		live.mu.Lock()
		for _, e := range live.vlog[in.key] {
			if e.id > req.After && len(out) < page {
				out = append(out, entryView(e.id, e.author, e.doc, e.at))
			}
		}
		live.mu.Unlock()
	} else {
		es, err := a.Store.AppLog(in.key, req.After, page)
		if err != nil {
			return nil, err
		}
		for _, e := range es {
			out = append(out, entryView(e.ID, e.Author, e.Doc, e.CreatedAt))
		}
	}
	return map[string]any{"entries": out, "more": len(out) == page}, nil
}

// mayModerateLog: Manage messages on an app channel; for a voice activity, whoever started it or Move members.
func (a *App) mayModerateLog(s *hub.Session, in *appInst) bool {
	if !in.voice {
		return a.Perms(s.Key(), in.channel)&perm.MANAGE_MESSAGES != 0
	}
	act := a.voiceActivity(in.channel)
	return act != nil && act.By == ident.AccountToken(s.Key()) || a.Perms(s.Key(), in.channel)&perm.MOVE_MEMBERS != 0
}

func (a *App) appLogRemove(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		instReq
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.logInstance(s, req.instReq)
	if err != nil {
		return nil, err
	}
	var author ed25519.PublicKey
	if in.voice {
		live.mu.Lock()
		for _, e := range live.vlog[in.key] {
			if e.id == req.ID {
				author = e.author
			}
		}
		live.mu.Unlock()
	} else if e, err := a.Store.AppLogEntry(in.key, req.ID); err == nil {
		author = e.Author
	}
	if author == nil {
		return nil, proto.Err("not_found", "no such entry")
	}
	if !author.Equal(s.Key()) && !a.mayModerateLog(s, in) {
		return nil, proto.Err("forbidden", "you can only remove your own")
	}
	if in.voice {
		live.mu.Lock()
		es := live.vlog[in.key]
		for i, e := range es {
			if e.id == req.ID {
				live.vlog[in.key] = append(es[:i:i], es[i+1:]...)
				break
			}
		}
		live.mu.Unlock()
	} else if err := a.Store.RemoveAppLog(in.key, req.ID); err != nil {
		return nil, err
	}
	toViewers(in.key, nil, "app.log.removed", map[string]any{"channel_id": in.channel, "voice": in.voice, "id": req.ID})
	return nil, nil
}

func (a *App) appLogClear(s *hub.Session, d json.RawMessage) (any, error) {
	var req instReq
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	in, err := a.logInstance(s, req)
	if err != nil {
		return nil, err
	}
	if !a.mayModerateLog(s, in) {
		return nil, proto.Err("forbidden", "only moderators (or whoever started the activity) can clear it")
	}
	if in.voice {
		live.mu.Lock()
		delete(live.vlog, in.key)
		live.mu.Unlock()
	} else if err := a.Store.ClearAppLog(in.key); err != nil {
		return nil, err
	}
	toViewers(in.key, nil, "app.log.cleared", map[string]any{"channel_id": in.channel, "voice": in.voice, "by": ident.AccountToken(s.Key())})
	return nil, nil
}

// dropVoiceLogs forgets a voice room's activity logs (activity stopped or room empty).
func dropVoiceLogs(prefix string) {
	live.mu.Lock()
	for k := range live.vlog {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(live.vlog, k)
		}
	}
	live.mu.Unlock()
}

var logLimit = &perMinute{hits: map[string][]time.Time{}}

// perMinute is a simple sliding-minute counter.
type perMinute struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *perMinute) allowN(id string, n int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-time.Minute)
	h := l.hits[id][:0]
	for _, t := range l.hits[id] {
		if t.After(cut) {
			h = append(h, t)
		}
	}
	if len(h) >= n {
		l.hits[id] = h
		return false
	}
	l.hits[id] = append(h, time.Now())
	return true
}

var _ = store.AppLogEntry{}
