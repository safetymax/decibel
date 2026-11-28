package app

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Scheduled events: anyone with CREATE_EVENTS plans one; members RSVP; the creator or a host
// (MANAGE_SERVER) removes it. The whole list is small and pushed on every change.

const eventsKeepMs = 6 * 3600_000 // ended events stay visible for 6 h

func (a *App) registerEvents() {
	a.Hub.Register("event.create", a.eventCreate)
	a.Hub.Register("event.delete", a.eventDelete)
	a.Hub.Register("event.rsvp", a.eventRSVP)
	a.Hub.Register("event.list", func(s *hub.Session, d json.RawMessage) (any, error) { return map[string]any{"events": a.visibleEvents(s)}, nil })
}

// visibleEvents hides events in channels the member can't see.
func (a *App) visibleEvents(s *hub.Session) []store.Event {
	out := []store.Event{}
	for _, e := range a.Store.Events(eventsKeepMs) {
		if e.ChannelID == nil || a.CanView(s.Key(), *e.ChannelID) {
			out = append(out, e)
		}
	}
	return out
}

func (a *App) pushEvents() {
	for _, s := range a.Hub.Sessions() {
		s.Send("events.update", map[string]any{"events": a.visibleEvents(s)})
	}
}

func (a *App) eventCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		StartsAt    int64  `json:"starts_at"`
		EndsAt      int64  `json:"ends_at"`
		ChannelID   *int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.CREATE_EVENTS); err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	now := time.Now().UnixMilli()
	switch {
	case req.Title == "" || utf8.RuneCountInString(req.Title) > 100:
		return nil, proto.Err("bad_request", "the title must be 1 to 100 characters")
	case utf8.RuneCountInString(req.Description) > 1000:
		return nil, proto.Err("bad_request", "the description can be up to 1000 characters")
	case req.StartsAt < now-5*60_000 || req.StartsAt > now+366*24*3600_000:
		return nil, proto.Err("bad_request", "the start must be in the next 12 months")
	case req.EndsAt != 0 && (req.EndsAt <= req.StartsAt || req.EndsAt > req.StartsAt+7*24*3600_000):
		return nil, proto.Err("bad_request", "the end must be after the start (at most 7 days later)")
	}
	if req.ChannelID != nil {
		if c, err := a.Store.Channel(*req.ChannelID); err != nil || c.Kind == "category" || !a.CanView(s.Key(), c.ID) {
			return nil, proto.Err("not_found", "no such channel")
		}
	}
	up, hour := a.Store.CountEvents(s.Key())
	if up >= 50 {
		return nil, proto.Err("too_many", "this server already has 50 upcoming events")
	}
	if hour >= 10 && a.Perms(s.Key(), 0)&perm.MANAGE_SERVER == 0 {
		return nil, &proto.Error{Code: "rate_limited", Msg: "you planned a lot of events in the last hour, try again later", RetryMs: 600_000}
	}
	id, err := a.Store.CreateEvent(store.Event{Title: req.Title, Description: req.Description, StartsAt: req.StartsAt, EndsAt: req.EndsAt, ChannelID: req.ChannelID}, s.Key())
	if err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "event.create", req.Title, "")
	a.pushEvents()
	return map[string]any{"id": id}, nil
}

func (a *App) eventDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ ID int64 `json:"id"` }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	creator, ok := a.Store.EventCreator(req.ID)
	if !ok {
		return nil, proto.Err("not_found", "no such event")
	}
	if string(creator) != string(s.Key()) && a.need(s.Key(), 0, perm.MANAGE_SERVER) != nil {
		return nil, proto.Err("forbidden", "only whoever planned it or a host can remove an event")
	}
	if err := a.Store.DeleteEvent(req.ID); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "event.delete", "", "")
	a.pushEvents()
	return nil, nil
}

func (a *App) eventRSVP(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID    int64 `json:"id"`
		Going bool  `json:"going"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	visible := false
	for _, e := range a.visibleEvents(s) {
		if e.ID == req.ID {
			visible = true
		}
	}
	if !visible {
		return nil, proto.Err("not_found", "no such event")
	}
	if err := a.Store.RSVP(req.ID, s.Key(), req.Going); err != nil {
		return nil, err
	}
	a.pushEvents()
	return nil, nil
}
