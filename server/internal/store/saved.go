package store

import (
	"crypto/ed25519"
	"time"
)

// SaveMessage bookmarks a message for one member (on = false removes it). Returns whether it is saved now.
func (s *Store) SaveMessage(k ed25519.PublicKey, id int64, on bool) error {
	if on {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO saved(key, message_id, created_at) VALUES(?,?,?)`, []byte(k), id, time.Now().UnixMilli())
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM saved WHERE key=? AND message_id=?`, []byte(k), id)
	return err
}

// SavedIDs: a member's saved message ids, newest saved first.
func (s *Store) SavedIDs(k ed25519.PublicKey, limit int) []int64 {
	rows, err := s.DB.Query(`SELECT message_id FROM saved WHERE key=? ORDER BY created_at DESC LIMIT ?`, []byte(k), limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

func (s *Store) SavedCount(k ed25519.PublicKey) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM saved WHERE key=?`, []byte(k)).Scan(&n)
	return n
}
