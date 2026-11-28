package store

import (
	"crypto/ed25519"
	"time"
)

// AppItem is one record a member added to an app channel's collection (a bug report, a wish).
type AppItem struct {
	ID         int64             `json:"id"`
	App        string            `json:"app"`
	Collection string            `json:"collection"`
	AuthorKey  ed25519.PublicKey `json:"-"`
	Doc        string            `json:"doc"`
	Status     string            `json:"status"`
	Note       string            `json:"note"`
	CreatedAt  int64             `json:"created_at"`
}

func (s *Store) AddAppItem(app, coll string, author ed25519.PublicKey, doc string) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO app_items(app, collection, author_key, doc, created_at) VALUES(?,?,?,?,?)`, app, coll, []byte(author), doc, time.Now().UnixMilli())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// AppItems lists a collection, newest first (limit <= 0: all).
func (s *Store) AppItems(app, coll string, limit int) ([]AppItem, error) {
	q := `SELECT id, app, collection, author_key, doc, status, note, created_at FROM app_items WHERE app=? AND (?='' OR collection=?) ORDER BY id DESC`
	args := []any{app, coll, coll}
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AppItem
	for rows.Next() {
		var it AppItem
		var k []byte
		rows.Scan(&it.ID, &it.App, &it.Collection, &k, &it.Doc, &it.Status, &it.Note, &it.CreatedAt)
		it.AuthorKey = ed25519.PublicKey(k)
		out = append(out, it)
	}
	return out, rows.Err()
}

// AppItemsSince counts what one author added to a collection since a time (rate limits).
func (s *Store) AppItemsSince(app, coll string, author ed25519.PublicKey, sinceMs int64) int {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM app_items WHERE app=? AND collection=? AND author_key=? AND created_at>=?`, app, coll, []byte(author), sinceMs).Scan(&n)
	return n
}

func (s *Store) SetAppItemStatus(id int64, status, note string) (bool, error) {
	r, err := s.DB.Exec(`UPDATE app_items SET status=?, note=? WHERE id=?`, status, note, id)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n > 0, nil
}

func (s *Store) DeleteAppItem(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM app_items WHERE id=?`, id)
	return err
}

// AppState returns the saved live state of an app instance ("channel:<id>"); ok=false when none.
func (s *Store) AppState(instance string) (doc string, rev int64, at int64, ok bool) {
	err := s.DB.QueryRow(`SELECT doc, rev, updated_at FROM app_state WHERE instance=?`, instance).Scan(&doc, &rev, &at)
	return doc, rev, at, err == nil
}

func (s *Store) SetAppState(instance, doc string, rev, at int64) error {
	_, err := s.DB.Exec(`INSERT INTO app_state(instance, doc, rev, updated_at) VALUES(?,?,?,?)
		ON CONFLICT(instance) DO UPDATE SET doc=excluded.doc, rev=excluded.rev, updated_at=excluded.updated_at`, instance, doc, rev, at)
	return err
}

// AppLogEntry is one entry of an app channel's log (whiteboard strokes, game moves).
type AppLogEntry struct {
	ID        int64             `json:"id"`
	Author    ed25519.PublicKey `json:"-"`
	Doc       string            `json:"-"`
	CreatedAt int64             `json:"at"`
}

func (s *Store) AddAppLog(instance string, author ed25519.PublicKey, doc string) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO app_log(instance, author, doc, created_at) VALUES(?,?,?,?)`, instance, []byte(author), doc, time.Now().UnixMilli())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// AppLog lists entries after id `after`, oldest first, at most limit.
func (s *Store) AppLog(instance string, after int64, limit int) ([]AppLogEntry, error) {
	rows, err := s.DB.Query(`SELECT id, author, doc, created_at FROM app_log WHERE instance=? AND id>? ORDER BY id LIMIT ?`, instance, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AppLogEntry
	for rows.Next() {
		var e AppLogEntry
		var k []byte
		rows.Scan(&e.ID, &k, &e.Doc, &e.CreatedAt)
		e.Author = k
		out = append(out, e)
	}
	return out, rows.Err()
}

// AppLogStats: how many entries and bytes an instance keeps.
func (s *Store) AppLogStats(instance string) (n int, bytes int64) {
	s.DB.QueryRow(`SELECT count(*), COALESCE(sum(length(doc)),0) FROM app_log WHERE instance=?`, instance).Scan(&n, &bytes)
	return
}

func (s *Store) AppLogEntry(instance string, id int64) (*AppLogEntry, error) {
	var e AppLogEntry
	var k []byte
	err := s.DB.QueryRow(`SELECT id, author, doc, created_at FROM app_log WHERE instance=? AND id=?`, instance, id).Scan(&e.ID, &k, &e.Doc, &e.CreatedAt)
	if err != nil {
		return nil, err
	}
	e.Author = k
	return &e, nil
}

func (s *Store) RemoveAppLog(instance string, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM app_log WHERE instance=? AND id=?`, instance, id)
	return err
}

func (s *Store) ClearAppLog(instance string) error {
	_, err := s.DB.Exec(`DELETE FROM app_log WHERE instance=?`, instance)
	return err
}
