package app

// Saved messages: personal bookmarks, kept on the server so every device of the member sees them.
// Only the member sees their list; messages they can no longer see are left out (not deleted).

import (
	"encoding/json"

	"decibel/internal/hub"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

const savedMax = 500

func (a *App) registerSaved() {
	a.Hub.Register("saved.toggle", a.savedToggle)
	a.Hub.Register("saved.list", a.savedList)
}

func (a *App) savedToggle(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64 `json:"message_id"`
		On        bool  `json:"on"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, _ := a.Store.Message(req.MessageID)
	if m == nil || a.Perms(s.Key(), m.ChannelID)&perm.VIEW == 0 {
		return nil, proto.Err("not_found", "no such message")
	}
	if req.On && a.Store.SavedCount(s.Key()) >= savedMax {
		return nil, proto.Err("bad_request", "you have 500 saved messages; remove some first")
	}
	if err := a.Store.SaveMessage(s.Key(), m.ID, req.On); err != nil {
		return nil, err
	}
	return map[string]any{"saved": req.On}, nil
}

func (a *App) savedList(s *hub.Session, d json.RawMessage) (any, error) {
	out := []*store.Message{}
	for _, id := range a.Store.SavedIDs(s.Key(), savedMax) {
		if m, _ := a.Store.Message(id); m != nil && a.Perms(s.Key(), m.ChannelID)&perm.VIEW != 0 {
			out = append(out, m)
		}
	}
	return map[string]any{"messages": out}, nil
}
