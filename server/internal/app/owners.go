package app

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"decibel/internal/hub"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Co-owners and owner notices (brainstorm 2026-11-25 §9, "permanent servers"): a server shouldn't
// depend on one person, and it tells its owners calmly when something needs a look (disk almost full,
// a backup failed) right in the app, without visiting the admin panel.

func (a *App) registerOwners() {
	a.Hub.Register("owner.set", a.ownerSet)
	a.Hub.Register("owner.notices", func(s *hub.Session, _ json.RawMessage) (any, error) {
		if !a.Store.IsOwner(s.Key()) {
			return map[string]any{"notices": []OwnerNotice{}}, nil
		}
		return map[string]any{"notices": a.OwnerNotices()}, nil
	})
	// Debug (only with --dev): raise a notice by hand, for tests and trying the banner.
	a.Hub.Register("dev.notice", func(s *hub.Session, d json.RawMessage) (any, error) {
		if !a.Dev || !a.Store.IsOwner(s.Key()) {
			return nil, proto.Err("forbidden", "only in --dev, for owners")
		}
		var n OwnerNotice
		if err := parse(d, &n); err != nil {
			return nil, err
		}
		a.SetOwnerNotice(n.ID, n.Level, n.Text, n.Where)
		return map[string]any{}, nil
	})
}

// owner.set: owners make another member a co-owner, or take it back (never the last owner).
func (a *App) ownerSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token string `json:"token"`
		Owner bool   `json:"owner"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if !a.Store.IsOwner(s.Key()) {
		return nil, proto.Err("forbidden", "only owners can change who owns the server")
	}
	k, err := tokenKey(req.Token)
	if err != nil {
		return nil, err
	}
	if !a.Store.IsMember(k) {
		return nil, proto.Err("not_found", "not a member")
	}
	if err := a.Store.SetOwner(k, req.Owner); err != nil {
		if err == store.ErrLastOwner {
			return nil, proto.Err("last_owner", "a server needs at least one owner: make someone else an owner first")
		}
		return nil, err
	}
	act := "owner.add"
	if !req.Owner {
		act = "owner.remove"
	}
	a.Store.Audit(s.Key(), act, req.Token, "")
	if m, _ := a.Store.Member(k); m != nil {
		a.Hub.BroadcastAll("members.update", map[string]any{"member": a.memberView(*m)})
	}
	return map[string]any{}, nil
}

// OwnerNotice is one thing the owners should know.
type OwnerNotice struct {
	ID    string `json:"id"`
	Level string `json:"level"` // info | warn
	Text  string `json:"text"`
	Where string `json:"where,omitempty"` // admin panel page that helps
	At    int64  `json:"at"`
}

var noticeMu sync.Mutex

// SetOwnerNotice shows (text != "") or clears a notice and tells the owners who are online.
func (a *App) SetOwnerNotice(id, level, text, where string) {
	noticeMu.Lock()
	key := "notice:" + id
	cur := a.Store.Meta(key)
	if text == "" {
		if cur == "" {
			noticeMu.Unlock()
			return
		}
		a.Store.SetMeta(key, "")
	} else {
		var old OwnerNotice
		json.Unmarshal([]byte(cur), &old)
		if old.Text == text && old.Level == level {
			noticeMu.Unlock()
			return
		}
		b, _ := json.Marshal(OwnerNotice{ID: id, Level: level, Text: text, Where: where, At: time.Now().UnixMilli()})
		a.Store.SetMeta(key, string(b))
		ids := strings.Fields(a.Store.Meta("notice_ids"))
		if !contains(ids, id) {
			a.Store.SetMeta("notice_ids", strings.Join(append(ids, id), " "))
		}
	}
	noticeMu.Unlock()
	ns := a.OwnerNotices()
	for _, k := range a.Store.OwnerKeys() {
		for _, s := range a.Hub.SessionsFor(k) {
			s.Send("owner.notices", map[string]any{"notices": ns})
		}
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func (a *App) OwnerNotices() []OwnerNotice {
	out := []OwnerNotice{}
	for _, id := range strings.Fields(a.Store.Meta("notice_ids")) {
		var n OwnerNotice
		if json.Unmarshal([]byte(a.Store.Meta("notice:"+id)), &n) == nil && n.Text != "" {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

