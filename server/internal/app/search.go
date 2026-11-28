package app

import (
	"encoding/json"
	"strings"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

const maxPins = 50

func (a *App) registerSearch() {
	a.Hub.Register("msg.search", a.msgSearch)
	a.Hub.Register("pin.set", a.pinSet)
	a.Hub.Register("pin.list", a.pinList)
	a.Hub.Register("mentions.list", a.mentionsList)
}

// mentionsList: the member's mentions inbox on this server (mentions, replies to them, and
// @everyone/@here unless everyone=false), in channels and threads they can view, newest first.
func (a *App) mentionsList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		BeforeID int64 `json:"before_id"`
		Everyone *bool `json:"everyone"`
		Limit    int   `json:"limit"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 25
	}
	var chans []int64
	chs, _ := a.Store.Channels()
	for _, c := range chs {
		if (c.Kind == "text" || c.Kind == "voice" || c.Kind == "forum") && a.Perms(s.Key(), c.ID)&perm.VIEW != 0 {
			chans = append(chans, c.ID)
		}
	}
	ms, err := a.Store.Mentions(chans, s.Key(), ident.AccountToken(s.Key()), req.Everyone == nil || *req.Everyone, req.BeforeID, req.Limit)
	if err != nil {
		return nil, err
	}
	return map[string]any{"messages": ms, "more": len(ms) == req.Limit}, nil
}

// msgSearch searches text channels the member can view. Filters: channel, author, has file/link.
func (a *App) msgSearch(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Query     string `json:"query"`
		ChannelID int64  `json:"channel_id"`
		Author    string `json:"author"`
		Has       string `json:"has"` // "", "file", "link"
		BeforeID  int64  `json:"before_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if len(req.Query) > 200 {
		return nil, proto.Err("bad_request", "search text too long")
	}
	q := store.SearchQuery{Text: req.Query, BeforeID: req.BeforeID, HasFile: req.Has == "file", HasLink: req.Has == "link", Limit: 25}
	if strings.TrimSpace(req.Query) == "" && req.Author == "" && req.Has == "" {
		return nil, proto.Err("bad_request", "type something to search for")
	}
	if req.Author != "" {
		k, err := tokenKey(req.Author)
		if err != nil {
			return nil, err
		}
		q.Author = k
	}
	chs, _ := a.Store.Channels()
	for _, c := range chs {
		if (c.Kind != "text" && c.Kind != "voice" && c.Kind != "forum") || (req.ChannelID != 0 && c.ID != req.ChannelID) {
			continue
		}
		if a.Perms(s.Key(), c.ID)&perm.VIEW != 0 {
			q.Channels = append(q.Channels, c.ID)
		}
	}
	ms, err := a.Store.Search(q)
	if err != nil {
		return nil, proto.Err("bad_request", "could not search for that")
	}
	return map[string]any{"messages": ms, "more": len(ms) == q.Limit}, nil
}

func (a *App) pinSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID     int64 `json:"id"`
		Pinned bool  `json:"pinned"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, err := a.Store.Message(req.ID)
	if err != nil || m == nil {
		return nil, proto.Err("not_found", "no such message")
	}
	if err := a.need(s.Key(), m.ChannelID, perm.VIEW|perm.MANAGE_MESSAGES); err != nil {
		return nil, err
	}
	ok, err := a.Store.Pin(m, s.Key(), req.Pinned, maxPins)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, proto.Err("pins_full", "this channel already has 50 pinned messages; unpin one first")
	}
	m, _ = a.Store.Message(req.ID)
	act := "pin"
	if !req.Pinned {
		act = "unpin"
	}
	a.Store.Audit(s.Key(), act, m.Author, "message in channel")
	a.Hub.Broadcast(m.ChannelID, "msg.edited", map[string]any{"message": m})
	return nil, nil
}

func (a *App) pinList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), req.ChannelID, perm.VIEW); err != nil {
		return nil, err
	}
	ms, err := a.Store.Pins(req.ChannelID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"messages": ms}, nil
}
