package app

import (
	"encoding/json"
	"sync"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/proto"
)

// Member status beyond online/offline: "idle" (away) or "dnd" (do not disturb: others see it and
// clients suppress pop-ups). Kept in memory, relayed like presence, cleared when they go offline.
type statuses struct {
	mu  sync.Mutex
	cur map[string]string
}

func (a *App) stats() *statuses {
	a.statusOnce.Do(func() { a.status = &statuses{cur: map[string]string{}} })
	return a.status
}

func (a *App) statusSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Status string `json:"status"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if req.Status != "" && req.Status != "idle" && req.Status != "dnd" {
		return nil, proto.Err("bad_request", "status must be idle, dnd or empty")
	}
	tok := ident.AccountToken(s.Key())
	st := a.stats()
	st.mu.Lock()
	if st.cur[tok] == req.Status {
		st.mu.Unlock()
		return nil, nil
	}
	if req.Status == "" {
		delete(st.cur, tok)
	} else {
		st.cur[tok] = req.Status
	}
	st.mu.Unlock()
	a.Hub.BroadcastAll("status", map[string]any{"token": tok, "status": req.Status})
	return nil, nil
}

func (a *App) clearStatus(tok string) {
	st := a.stats()
	st.mu.Lock()
	_, had := st.cur[tok]
	delete(st.cur, tok)
	st.mu.Unlock()
	if had {
		a.Hub.BroadcastAll("status", map[string]any{"token": tok, "status": ""})
	}
}

func (a *App) statusSnapshot() map[string]string {
	st := a.stats()
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make(map[string]string, len(st.cur))
	for k, v := range st.cur {
		out[k] = v
	}
	return out
}
