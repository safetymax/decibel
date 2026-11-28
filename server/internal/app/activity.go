package app

import (
	"encoding/json"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/proto"
)

// Game activity ("Playing Valheim"): set by the member's own client (opt-in, per server), kept in
// memory only, relayed like presence, gone when their last session closes. Never stored or logged.
type Activity struct {
	Name      string `json:"name"`
	Details   string `json:"details,omitempty"`
	State     string `json:"state,omitempty"`
	StartedAt int64  `json:"started_at,omitempty"`
	Party     []int  `json:"party,omitempty"` // [current, max]
}

type activities struct {
	mu   sync.Mutex
	cur  map[string]Activity // token -> activity
	last map[string]time.Time
}

func (a *App) acts() *activities {
	a.actOnce.Do(func() { a.activity = &activities{cur: map[string]Activity{}, last: map[string]time.Time{}} })
	return a.activity
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func (a *App) activitySet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Activity *Activity `json:"activity"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	tok := ident.AccountToken(s.Key())
	st := a.acts()
	st.mu.Lock()
	if t, ok := st.last[tok]; ok && time.Since(t) < 2*time.Second {
		st.mu.Unlock()
		return nil, &proto.Error{Code: "rate_limited", Msg: "activity updates at most every 2 s", RetryMs: 2000}
	}
	st.last[tok] = time.Now()
	var out *Activity
	if req.Activity != nil {
		v := *req.Activity
		v.Name, v.Details, v.State = clip(v.Name, 64), clip(v.Details, 128), clip(v.State, 128)
		if v.Name == "" {
			st.mu.Unlock()
			return nil, proto.Err("bad_request", "an activity needs a name")
		}
		if len(v.Party) != 2 || v.Party[0] < 0 || v.Party[1] < 1 || v.Party[0] > v.Party[1] || v.Party[1] > 1000 {
			v.Party = nil
		}
		if v.StartedAt < 0 || v.StartedAt > time.Now().Add(time.Minute).UnixMilli() {
			v.StartedAt = 0
		}
		st.cur[tok] = v
		out = &v
	} else {
		delete(st.cur, tok)
	}
	st.mu.Unlock()
	a.Hub.BroadcastAll("activity", map[string]any{"token": tok, "activity": out})
	return nil, nil
}

// clearActivity runs when a member's last session closes.
func (a *App) clearActivity(tok string) {
	st := a.acts()
	st.mu.Lock()
	_, had := st.cur[tok]
	delete(st.cur, tok)
	delete(st.last, tok)
	st.mu.Unlock()
	if had {
		a.Hub.BroadcastAll("activity", map[string]any{"token": tok, "activity": nil})
	}
}

func (a *App) activitySnapshot() map[string]Activity {
	st := a.acts()
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]Activity, len(st.cur))
	for k, v := range st.cur {
		out[k] = v
	}
	return out
}
