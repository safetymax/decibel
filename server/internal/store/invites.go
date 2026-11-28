package store

import (
	"crypto/ed25519"
	"database/sql"
)

type Invite struct {
	Code      string `json:"code"`
	Uses      int    `json:"uses"`
	MaxUses   int    `json:"max_uses"`
	ExpiresAt int64  `json:"expires_at"`
	RoleID    *int64 `json:"role_id,omitempty"`
}

func (s *Store) CreateInvite(code string, by ed25519.PublicKey, maxUses int, expiresAt int64, roleID *int64) error {
	_, err := s.DB.Exec(`INSERT INTO invites(code, created_by, max_uses, expires_at, role_id) VALUES(?,?,?,?,?)`, code, []byte(by), maxUses, expiresAt, roleID)
	return err
}

// UseInvite atomically consumes one use; returns nil invite if unusable.
func (s *Store) UseInvite(code string) (*Invite, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var inv Invite
	var role sql.NullInt64
	err = tx.QueryRow(`SELECT code, uses, max_uses, expires_at, role_id FROM invites WHERE code=?`, code).Scan(&inv.Code, &inv.Uses, &inv.MaxUses, &inv.ExpiresAt, &role)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if (inv.MaxUses > 0 && inv.Uses >= inv.MaxUses) || (inv.ExpiresAt > 0 && inv.ExpiresAt <= now()) {
		return nil, nil
	}
	if _, err := tx.Exec(`UPDATE invites SET uses=uses+1 WHERE code=?`, code); err != nil {
		return nil, err
	}
	if role.Valid {
		inv.RoleID = &role.Int64
	}
	return &inv, tx.Commit()
}

func (s *Store) Invites() ([]Invite, error) {
	rows, err := s.DB.Query(`SELECT code, uses, max_uses, expires_at, role_id FROM invites ORDER BY rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Invite
	for rows.Next() {
		var inv Invite
		var role sql.NullInt64
		rows.Scan(&inv.Code, &inv.Uses, &inv.MaxUses, &inv.ExpiresAt, &role)
		if role.Valid {
			inv.RoleID = &role.Int64
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *Store) DeleteInvite(code string) error {
	_, err := s.DB.Exec(`DELETE FROM invites WHERE code=?`, code)
	return err
}

// InviteUsable reports whether code exists, has uses left and has not expired (without consuming it).
func (s *Store) InviteUsable(code string) bool {
	var uses, max int
	var exp int64
	if err := s.DB.QueryRow(`SELECT uses, max_uses, expires_at FROM invites WHERE code=?`, code).Scan(&uses, &max, &exp); err != nil {
		return false
	}
	return (max == 0 || uses < max) && (exp == 0 || exp > now())
}

