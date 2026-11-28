package store

import (
	"crypto/ed25519"
	"encoding/json"
)

func (s *Store) SetProfile(k ed25519.PublicKey, doc string, sig []byte, updated int64) error {
	_, err := s.DB.Exec(`UPDATE members SET profile_json=?, profile_sig=?, profile_updated=? WHERE key=?`, doc, sig, updated, []byte(k))
	return err
}

// ProfileName is the display name in a member's signed profile ("" when none).
func (s *Store) ProfileName(k ed25519.PublicKey) string {
	var doc string
	s.DB.QueryRow(`SELECT COALESCE(profile_json, '') FROM members WHERE key=?`, []byte(k)).Scan(&doc)
	var v struct {
		Name string `json:"name"`
	}
	json.Unmarshal([]byte(doc), &v)
	return v.Name
}

// IsBot reports whether a member's signed profile says it is a bot.
func (s *Store) IsBot(k ed25519.PublicKey) bool {
	var doc string
	s.DB.QueryRow(`SELECT COALESCE(profile_json, '') FROM members WHERE key=?`, []byte(k)).Scan(&doc)
	var v struct {
		Bot bool `json:"bot"`
	}
	json.Unmarshal([]byte(doc), &v)
	return v.Bot
}
