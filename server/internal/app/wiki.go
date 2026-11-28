package app

// Wiki channels: pages of Markdown (server guide, rules, build plans). Reading needs VIEW; creating
// and editing needs SEND in the channel (deny Send to make a wiki read-only); deleting needs
// MANAGE_MESSAGES or being the page's creator. Saves carry the version they started from: if someone
// saved in between, the save is refused with the current page (no silent overwrite).
// History keeps the last 50 versions per page; restoring = saving an old version again.

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

const (
	wikiMaxPages = 200
	wikiMaxBody  = 100_000
	wikiMaxTitle = 100
)

func (a *App) registerWiki() {
	a.Hub.Register("wiki.list", a.wikiList)
	a.Hub.Register("wiki.get", a.wikiGet)
	a.Hub.Register("wiki.save", a.wikiSave)
	a.Hub.Register("wiki.delete", a.wikiDelete)
	a.Hub.Register("wiki.history", a.wikiHistory)
	a.Hub.Register("wiki.revision", a.wikiRevision)
}

type wikiOut struct {
	*store.WikiPage
	UpdatedBy string `json:"updated_by"`
	CreatedBy string `json:"created_by"`
}

func wikiJSON(p *store.WikiPage) wikiOut {
	return wikiOut{p, ident.AccountToken(p.UpdatedBy), ident.AccountToken(p.CreatedBy)}
}

// wikiChannel: the channel must be a wiki the session may use with these bits.
func (a *App) wikiChannel(s *hub.Session, id int64, bits uint64) error {
	ch, err := a.Store.Channel(id)
	if err != nil || ch == nil || ch.Kind != "wiki" || a.Perms(s.Key(), id)&perm.VIEW == 0 {
		return proto.Err("not_found", "no such wiki")
	}
	return a.need(s.Key(), id, bits)
}

func (a *App) wikiPageFor(s *hub.Session, id int64, bits uint64) (*store.WikiPage, error) {
	p := a.Store.WikiPage(id)
	if p == nil {
		return nil, proto.Err("not_found", "that page is gone")
	}
	if err := a.wikiChannel(s, p.ChannelID, bits); err != nil {
		return nil, err
	}
	return p, nil
}

func (a *App) wikiList(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.wikiChannel(s, req.ChannelID, perm.VIEW); err != nil {
		return nil, err
	}
	out := []wikiOut{}
	for _, p := range a.Store.WikiPages(req.ChannelID) {
		out = append(out, wikiJSON(p))
	}
	return map[string]any{"pages": out}, nil
}

func (a *App) wikiGet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	p, err := a.wikiPageFor(s, req.ID, perm.VIEW)
	if err != nil {
		return nil, err
	}
	return map[string]any{"page": wikiJSON(p)}, nil
}

func (a *App) wikiSave(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID   int64  `json:"channel_id"`
		ID          int64  `json:"id"`
		Title       string `json:"title"`
		Body        string `json:"body"`
		BaseVersion int    `json:"base_version"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > wikiMaxTitle || strings.ContainsAny(title, "\n\r") {
		return nil, proto.Err("bad_request", "a page needs a title (100 characters at most)")
	}
	if len(req.Body) > wikiMaxBody || !utf8.ValidString(req.Body) {
		return nil, proto.Err("bad_request", "the page is too long (100,000 characters at most)")
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	var p *store.WikiPage
	if req.ID == 0 {
		if err := a.wikiChannel(s, req.ChannelID, perm.VIEW|perm.SEND); err != nil {
			return nil, err
		}
		if len(a.Store.WikiPages(req.ChannelID)) >= wikiMaxPages {
			return nil, proto.Err("bad_request", "this wiki has 200 pages; remove some first")
		}
		var err error
		if p, err = a.Store.WikiCreate(req.ChannelID, title, req.Body, s.Key()); err != nil {
			return nil, err
		}
	} else {
		cur, err := a.wikiPageFor(s, req.ID, perm.VIEW|perm.SEND)
		if err != nil {
			return nil, err
		}
		np, ok, err := a.Store.WikiUpdate(cur.ID, req.BaseVersion, title, req.Body, s.Key())
		if err != nil {
			return nil, err
		}
		if !ok {
			// someone saved in between: hand back theirs, the client keeps the editor text
			return map[string]any{"conflict": true, "page": wikiJSON(np)}, nil
		}
		p = np
	}
	list := *p
	list.Body = ""
	a.Hub.Broadcast(p.ChannelID, "wiki.changed", map[string]any{"channel_id": p.ChannelID, "page": wikiJSON(&list)})
	return map[string]any{"page": wikiJSON(p)}, nil
}

func (a *App) wikiDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	p, err := a.wikiPageFor(s, req.ID, perm.VIEW)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(p.CreatedBy, s.Key()) && a.Perms(s.Key(), p.ChannelID)&perm.MANAGE_MESSAGES == 0 {
		return nil, proto.Err("forbidden", "only the page's creator or a moderator can delete it")
	}
	if err := a.Store.WikiDelete(p.ID); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "wiki.delete", p.Title, "")
	a.Hub.Broadcast(p.ChannelID, "wiki.changed", map[string]any{"channel_id": p.ChannelID, "deleted": p.ID})
	return nil, nil
}

func (a *App) wikiHistory(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if _, err := a.wikiPageFor(s, req.ID, perm.VIEW); err != nil {
		return nil, err
	}
	type rev struct {
		store.WikiRevision
		EditedBy string `json:"edited_by"`
	}
	out := []rev{}
	for _, r := range a.Store.WikiRevisions(req.ID) {
		out = append(out, rev{r, ident.AccountToken(r.EditedBy)})
	}
	return map[string]any{"revisions": out}, nil
}

func (a *App) wikiRevision(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID      int64 `json:"id"`
		Version int   `json:"version"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if _, err := a.wikiPageFor(s, req.ID, perm.VIEW); err != nil {
		return nil, err
	}
	r := a.Store.WikiRevision(req.ID, req.Version)
	if r == nil {
		return nil, proto.Err("not_found", "that version is no longer kept")
	}
	return map[string]any{"revision": map[string]any{"version": r.Version, "title": r.Title, "body": r.Body, "edited_at": r.EditedAt, "edited_by": ident.AccountToken(r.EditedBy)}}, nil
}
