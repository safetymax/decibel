package app

import (
	"context"
	"encoding/json"
	"time"

	"decibel/internal/apps"
	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// App channels: the page itself runs sandboxed in the client; these calls are its only way to data.
func (a *App) registerApps() {
	a.Hub.Register("apps.list", a.appsList)
	a.Hub.Register("app.feed", a.appFeed)
	a.Hub.Register("app.list", a.appList)
	a.Hub.Register("app.add", a.appAdd)
	a.registerAppState()
	a.registerButtons()
	a.registerAppLive()
}

func (a *App) appsList(s *hub.Session, _ json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	out := []any{}
	for _, m := range a.Apps.List() {
		if !m.In("channel") {
			continue
		}
		out = append(out, m.Public())
	}
	return map[string]any{"apps": out}, nil
}

// appChannel checks the caller may see an app channel and returns it with its manifest.
func (a *App) appChannel(s *hub.Session, id int64) (*store.Channel, *apps.Manifest, error) {
	ch, err := a.Store.Channel(id)
	if err != nil || ch.Kind != "app" {
		return nil, nil, proto.Err("not_found", "no such app channel")
	}
	if err := a.need(s.Key(), ch.ID, perm.VIEW); err != nil {
		return nil, nil, err
	}
	m := a.Apps.Get(ch.App)
	if m == nil {
		return nil, nil, proto.Err("not_found", "this app was removed from the server")
	}
	return ch, m, nil
}

func (a *App) appFeed(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		Feed      string `json:"feed"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	_, m, err := a.appChannel(s, req.ChannelID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	data, at, ferr := a.Apps.FeedData(ctx, m, req.Feed)
	if ferr != nil {
		return nil, proto.Err("feed_failed", ferr.Error())
	}
	return map[string]any{"data": data, "fetched_at": at.UnixMilli()}, nil
}

func (a *App) appItemsView(m *apps.Manifest, coll string) ([]map[string]any, error) {
	items, err := a.Store.AppItems(m.ID, coll, 200)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, it := range items {
		out = append(out, map[string]any{"id": it.ID, "collection": it.Collection, "author": ident.AccountToken(it.AuthorKey),
			"doc": json.RawMessage(it.Doc), "status": it.Status, "note": it.Note, "created_at": it.CreatedAt})
	}
	return out, nil
}

func (a *App) appList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID  int64  `json:"channel_id"`
		Collection string `json:"collection"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	_, m, err := a.appChannel(s, req.ChannelID)
	if err != nil {
		return nil, err
	}
	if _, ok := m.Collections[req.Collection]; !ok {
		return nil, proto.Err("not_found", "no such collection")
	}
	items, err := a.appItemsView(m, req.Collection)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items}, nil
}

func (a *App) appAdd(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID  int64           `json:"channel_id"`
		Collection string          `json:"collection"`
		Doc        json.RawMessage `json:"doc"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	ch, m, err := a.appChannel(s, req.ChannelID)
	if err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), ch.ID, perm.SEND); err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	c, ok := m.Collections[req.Collection]
	if !ok {
		return nil, proto.Err("not_found", "no such collection")
	}
	per := c.PerDay
	if per <= 0 {
		per = 20
	}
	if a.Store.AppItemsSince(m.ID, req.Collection, s.Key(), time.Now().Add(-24*time.Hour).UnixMilli()) >= per {
		return nil, proto.Err("rate_limited", "that's enough for today, thank you")
	}
	doc, cerr := c.CleanDoc(req.Doc)
	if cerr != nil {
		return nil, proto.Err("bad_request", cerr.Error())
	}
	id, err := a.Store.AddAppItem(m.ID, req.Collection, s.Key(), doc)
	if err != nil {
		return nil, err
	}
	a.Hub.Broadcast(ch.ID, "app.changed", map[string]any{"channel_id": ch.ID, "collection": req.Collection})
	return map[string]any{"id": id}, nil
}
