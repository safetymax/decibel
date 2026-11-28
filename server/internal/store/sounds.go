package store

import (
	"crypto/ed25519"

	"decibel/internal/ident"
)

// Sound is a soundboard clip (a checked WAV file, see internal/sound).
type Sound struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Hash       string `json:"hash"`
	DurationMs int    `json:"duration_ms"`
	CreatedBy  string `json:"created_by"`
}

func (s *Store) CreateSound(name, hash string, durMs int, by ed25519.PublicKey) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO sounds(name, hash, duration_ms, created_by, created_at) VALUES(?,?,?,?,?)`, name, hash, durMs, []byte(by), now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) DeleteSound(id int64) (bool, error) {
	r, err := s.DB.Exec(`DELETE FROM sounds WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}

func (s *Store) SoundByID(id int64) *Sound {
	var x Sound
	var by []byte
	if s.DB.QueryRow(`SELECT id, name, hash, duration_ms, created_by FROM sounds WHERE id=?`, id).Scan(&x.ID, &x.Name, &x.Hash, &x.DurationMs, &by) != nil {
		return nil
	}
	x.CreatedBy = ident.AccountToken(ed25519.PublicKey(by))
	return &x
}

func (s *Store) Sounds() ([]Sound, error) {
	rows, err := s.DB.Query(`SELECT id, name, hash, duration_ms, created_by FROM sounds ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Sound{}
	for rows.Next() {
		var x Sound
		var by []byte
		rows.Scan(&x.ID, &x.Name, &x.Hash, &x.DurationMs, &by)
		x.CreatedBy = ident.AccountToken(ed25519.PublicKey(by))
		out = append(out, x)
	}
	return out, rows.Err()
}
