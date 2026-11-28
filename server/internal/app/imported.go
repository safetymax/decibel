package app

// Imported writers (after moving a server from Discord): their messages show their old name until
// someone with Manage server says which member they are now. Then those messages become that
// member's (their picture and profile), still tagged with where they came from. Undo puts them back.

import (
	"crypto/ed25519"
	"encoding/json"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
)

type importedWriter struct {
	Writer string `json:"writer"` // the stand-in token while unassigned
	Name   string `json:"name"`
	Origin string `json:"origin"`
	Count  int    `json:"count"`
	Member string `json:"member,omitempty"` // set when assigned
	LastAt int64  `json:"last_at"`
}

func (a *App) registerImported() {
	h := a.Hub
	h.Register("imported.writers", a.importedWriters)
	h.Register("imported.assign", a.importedAssign)
	h.Register("imported.unassign", a.importedUnassign)
}

func (a *App) importedWriters(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	rows, err := a.Store.DB.Query(`SELECT author_key, webhook, origin, COUNT(*), MAX(created_at) FROM messages WHERE origin<>'' AND webhook<>'' AND deleted=0 GROUP BY author_key, webhook, origin ORDER BY COUNT(*) DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	// Read all rows first: the store has one connection, so no other query while these are open.
	type row struct {
		k []byte
		w importedWriter
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.k, &r.w.Name, &r.w.Origin, &r.w.Count, &r.w.LastAt); err != nil {
			rows.Close()
			return nil, err
		}
		got = append(got, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []importedWriter{}
	for _, r := range got {
		w := r.w
		tok := ident.AccountToken(ed25519.PublicKey(r.k))
		if a.Store.IsMember(ed25519.PublicKey(r.k)) {
			w.Member = tok
			w.Writer = a.Store.Meta("imported_writer:" + tok + ":" + w.Name)
		} else {
			w.Writer = tok
		}
		out = append(out, w)
	}
	return map[string]any{"writers": out}, nil
}

func (a *App) importedAssign(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ Writer, Member string }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	wk, err1 := tokenKey(req.Writer)
	mk, err2 := tokenKey(req.Member)
	if err1 != nil || err2 != nil {
		return nil, proto.Err("bad_request", "unknown writer or member")
	}
	if a.Store.IsMember(wk) {
		return nil, proto.Err("bad_request", "those messages already belong to a member")
	}
	if !a.Store.IsMember(mk) {
		return nil, proto.Err("not_found", "that person is not a member here")
	}
	var name string
	a.Store.DB.QueryRow(`SELECT webhook FROM messages WHERE author_key=? AND origin<>'' LIMIT 1`, []byte(wk)).Scan(&name)
	if name == "" {
		return nil, proto.Err("not_found", "no imported messages from that writer")
	}
	r, err := a.Store.DB.Exec(`UPDATE messages SET author_key=? WHERE author_key=? AND origin<>''`, []byte(mk), []byte(wk))
	if err != nil {
		return nil, err
	}
	n, _ := r.RowsAffected()
	// Remember the stand-in so Undo can put exactly these messages back.
	a.Store.SetMeta("imported_writer:"+req.Member+":"+name, req.Writer)
	a.Store.Audit(s.Key(), "imported.assign", name, req.Member)
	a.Hub.BroadcastAll("imported.moved", map[string]any{"from": req.Writer, "to": req.Member, "name": name})
	return map[string]any{"messages": n}, nil
}

func (a *App) importedUnassign(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct{ Member, Name string }
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	writer := a.Store.Meta("imported_writer:" + req.Member + ":" + req.Name)
	wk, err1 := tokenKey(writer)
	mk, err2 := tokenKey(req.Member)
	if err1 != nil || err2 != nil {
		return nil, proto.Err("not_found", "nothing to undo")
	}
	if _, err := a.Store.DB.Exec(`UPDATE messages SET author_key=? WHERE author_key=? AND origin<>'' AND webhook=?`, []byte(wk), []byte(mk), req.Name); err != nil {
		return nil, err
	}
	a.Store.SetMeta("imported_writer:"+req.Member+":"+req.Name, "")
	a.Store.Audit(s.Key(), "imported.unassign", req.Name, req.Member)
	a.Hub.BroadcastAll("imported.moved", map[string]any{"from": req.Member, "to": writer, "name": req.Name})
	return nil, nil
}
