package store

import (
	"crypto/ed25519"
	"database/sql"
	"time"
)

// WikiPage is one page of a wiki channel. Body is Markdown (empty in list results).
type WikiPage struct {
	ID        int64             `json:"id"`
	ChannelID int64             `json:"channel_id"`
	Title     string            `json:"title"`
	Body      string            `json:"body,omitempty"`
	Position  int               `json:"position"`
	Version   int               `json:"version"`
	CreatedBy ed25519.PublicKey `json:"-"`
	UpdatedBy ed25519.PublicKey `json:"-"`
	UpdatedAt int64             `json:"updated_at"`
}

type WikiRevision struct {
	Version  int               `json:"version"`
	Title    string            `json:"title"`
	Body     string            `json:"body,omitempty"`
	EditedBy ed25519.PublicKey `json:"-"`
	EditedAt int64             `json:"edited_at"`
}

const wikiKeepRevisions = 50

func scanWiki(sc interface{ Scan(...any) error }, withBody bool) (*WikiPage, error) {
	var p WikiPage
	var cb, ub []byte
	var err error
	if withBody {
		err = sc.Scan(&p.ID, &p.ChannelID, &p.Title, &p.Body, &p.Position, &p.Version, &cb, &ub, &p.UpdatedAt)
	} else {
		err = sc.Scan(&p.ID, &p.ChannelID, &p.Title, &p.Position, &p.Version, &cb, &ub, &p.UpdatedAt)
	}
	p.CreatedBy, p.UpdatedBy = cb, ub
	return &p, err
}

func (s *Store) WikiPages(channelID int64) []*WikiPage {
	rows, err := s.DB.Query(`SELECT id, channel_id, title, position, version, created_by, updated_by, updated_at FROM wiki_pages WHERE channel_id=? ORDER BY position, id`, channelID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []*WikiPage{}
	for rows.Next() {
		if p, err := scanWiki(rows, false); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func (s *Store) WikiPage(id int64) *WikiPage {
	p, err := scanWiki(s.DB.QueryRow(`SELECT id, channel_id, title, body, position, version, created_by, updated_by, updated_at FROM wiki_pages WHERE id=?`, id), true)
	if err != nil {
		return nil
	}
	return p
}

// WikiCreate adds a page at the end of the channel's list (version 1, first revision kept).
func (s *Store) WikiCreate(channelID int64, title, body string, by ed25519.PublicKey) (*WikiPage, error) {
	now := time.Now().UnixMilli()
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var pos int
	tx.QueryRow(`SELECT COALESCE(MAX(position), -1) + 1 FROM wiki_pages WHERE channel_id=?`, channelID).Scan(&pos)
	r, err := tx.Exec(`INSERT INTO wiki_pages(channel_id, title, body, position, version, created_by, updated_by, updated_at) VALUES(?,?,?,?,1,?,?,?)`, channelID, title, body, pos, []byte(by), []byte(by), now)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO wiki_revisions(page_id, version, title, body, edited_by, edited_at) VALUES(?,1,?,?,?,?)`, id, title, body, []byte(by), now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.WikiPage(id), nil
}

// WikiUpdate saves a new version if the page is still at base. ok=false: someone else saved first.
func (s *Store) WikiUpdate(id int64, base int, title, body string, by ed25519.PublicKey) (*WikiPage, bool, error) {
	now := time.Now().UnixMilli()
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	r, err := tx.Exec(`UPDATE wiki_pages SET title=?, body=?, version=version+1, updated_by=?, updated_at=? WHERE id=? AND version=?`, title, body, []byte(by), now, id, base)
	if err != nil {
		return nil, false, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		tx.Rollback() // release the connection before reading (SQLite has one)
		return s.WikiPage(id), false, nil
	}
	if _, err := tx.Exec(`INSERT INTO wiki_revisions(page_id, version, title, body, edited_by, edited_at) VALUES(?,?,?,?,?,?)`, id, base+1, title, body, []byte(by), now); err != nil {
		return nil, false, err
	}
	tx.Exec(`DELETE FROM wiki_revisions WHERE page_id=? AND version<=?`, id, base+1-wikiKeepRevisions)
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return s.WikiPage(id), true, nil
}

func (s *Store) WikiDelete(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM wiki_pages WHERE id=?`, id)
	return err
}

// WikiRevisions: newest first, without bodies unless version is given.
func (s *Store) WikiRevisions(id int64) []WikiRevision {
	rows, err := s.DB.Query(`SELECT version, title, edited_by, edited_at FROM wiki_revisions WHERE page_id=? ORDER BY version DESC`, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []WikiRevision{}
	for rows.Next() {
		var r WikiRevision
		var by []byte
		rows.Scan(&r.Version, &r.Title, &by, &r.EditedAt)
		r.EditedBy = by
		out = append(out, r)
	}
	return out
}

func (s *Store) WikiRevision(id int64, version int) *WikiRevision {
	var r WikiRevision
	var by []byte
	err := s.DB.QueryRow(`SELECT version, title, body, edited_by, edited_at FROM wiki_revisions WHERE page_id=? AND version=?`, id, version).Scan(&r.Version, &r.Title, &r.Body, &by, &r.EditedAt)
	if err == sql.ErrNoRows || err != nil {
		return nil
	}
	r.EditedBy = by
	return &r
}
