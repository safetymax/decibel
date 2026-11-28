package store

import (
	"crypto/ed25519"

	"decibel/internal/ident"
)

type Emoji struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
}

func (s *Store) CreateEmoji(name, hash string, by ed25519.PublicKey) error {
	_, err := s.DB.Exec(`INSERT INTO emoji(name, hash, created_by, created_at) VALUES(?,?,?,?)`, name, hash, []byte(by), now())
	return err
}

func (s *Store) DeleteEmoji(name string) error {
	_, err := s.DB.Exec(`DELETE FROM emoji WHERE name=?`, name)
	return err
}

func (s *Store) EmojiExists(name string) bool {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM emoji WHERE name=?`, name).Scan(&n)
	return n == 1
}

func (s *Store) Emoji() ([]Emoji, error) {
	rows, err := s.DB.Query(`SELECT name, hash FROM emoji ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Emoji{}
	for rows.Next() {
		var e Emoji
		rows.Scan(&e.Name, &e.Hash)
		out = append(out, e)
	}
	return out, rows.Err()
}

type AuditEntry struct {
	ID     int64  `json:"id"`
	At     int64  `json:"at"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

func (s *Store) Audit(actor ed25519.PublicKey, action, target, detail string) error {
	_, err := s.DB.Exec(`INSERT INTO audit(at, actor_key, action, target, detail) VALUES(?,?,?,?,?)`, now(), []byte(actor), action, target, detail)
	return err
}

func (s *Store) AuditList(beforeID int64, limit int) ([]AuditEntry, error) {
	if beforeID <= 0 {
		beforeID = 1 << 62
	}
	rows, err := s.DB.Query(`SELECT id, at, actor_key, action, target, detail FROM audit WHERE id<? ORDER BY id DESC LIMIT ?`, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var a AuditEntry
		var k []byte
		rows.Scan(&a.ID, &a.At, &k, &a.Action, &a.Target, &a.Detail)
		a.Actor = ident.AccountToken(k)
		out = append(out, a)
	}
	return out, rows.Err()
}
