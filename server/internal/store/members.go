package store

import (
	"errors"
	"crypto/ed25519"
	"database/sql"
	"time"

	"decibel/internal/ident"
)

func now() int64 { return time.Now().UnixMilli() }

func (s *Store) IsMember(k ed25519.PublicKey) bool {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM members WHERE key=?`, []byte(k)).Scan(&n)
	return n == 1
}

func (s *Store) IsOwner(k ed25519.PublicKey) bool {
	var o int
	s.DB.QueryRow(`SELECT owner FROM members WHERE key=?`, []byte(k)).Scan(&o)
	return o == 1
}

func (s *Store) HasOwner() bool {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM members WHERE owner=1`).Scan(&n)
	return n > 0
}

func (s *Store) AddMember(k ed25519.PublicKey, owner bool) error {
	o := 0
	if owner {
		o = 1
	}
	_, err := s.DB.Exec(`INSERT INTO members(key, token, joined_at, owner) VALUES(?,?,?,?) ON CONFLICT(key) DO NOTHING`,
		[]byte(k), ident.AccountToken(k), now(), o)
	return err
}

func (s *Store) RemoveMember(k ed25519.PublicKey) error {
	_, err := s.DB.Exec(`DELETE FROM members WHERE key=?`, []byte(k))
	return err
}

// JoinedAt returns the member's join time in ms (0 if not a member).
func (s *Store) JoinedAt(k ed25519.PublicKey) int64 {
	var t int64
	s.DB.QueryRow(`SELECT joined_at FROM members WHERE key=?`, []byte(k)).Scan(&t)
	return t
}

func (s *Store) TimeoutUntil(k ed25519.PublicKey) int64 {
	var t int64
	s.DB.QueryRow(`SELECT timeout_until FROM members WHERE key=?`, []byte(k)).Scan(&t)
	return t
}

func (s *Store) SetTimeout(k ed25519.PublicKey, until int64) error {
	_, err := s.DB.Exec(`UPDATE members SET timeout_until=? WHERE key=?`, until, []byte(k))
	return err
}

func (s *Store) IsBanned(k ed25519.PublicKey) bool {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM bans WHERE key=?`, []byte(k)).Scan(&n)
	return n == 1
}

func (s *Store) Ban(k ed25519.PublicKey, reason string, by ed25519.PublicKey) error {
	_, err := s.DB.Exec(`INSERT INTO bans(key, reason, by_key, at) VALUES(?,?,?,?) ON CONFLICT(key) DO UPDATE SET reason=excluded.reason`,
		[]byte(k), reason, []byte(by), now())
	if err == nil {
		err = s.RemoveMember(k)
	}
	return err
}

func (s *Store) Unban(k ed25519.PublicKey) error {
	_, err := s.DB.Exec(`DELETE FROM bans WHERE key=?`, []byte(k))
	return err
}

type Ban struct {
	Key    []byte `json:"key"`
	Token  string `json:"token"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
	Shared bool   `json:"shared,omitempty"`
}

func (s *Store) Bans() ([]Ban, error) {
	rows, err := s.DB.Query(`SELECT key, reason, at, shared FROM bans ORDER BY at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Ban
	for rows.Next() {
		var b Ban
		rows.Scan(&b.Key, &b.Reason, &b.At, &b.Shared)
		b.Token = ident.AccountToken(b.Key)
		out = append(out, b)
	}
	return out, rows.Err()
}

type Member struct {
	Key            []byte `json:"-"`
	Token          string `json:"token"`
	JoinedAt       int64  `json:"joined_at"`
	Owner          bool   `json:"owner"`
	TimeoutUntil   int64  `json:"timeout_until"`
	Roles          []int64 `json:"roles"`
	Profile        string `json:"profile,omitempty"`     // signed doc (canonical JSON)
	ProfileSig     []byte `json:"profile_sig,omitempty"` // base64 std in JSON
	ProfileUpdated int64  `json:"-"`
}

func (s *Store) Members() ([]Member, error) {
	rows, err := s.DB.Query(`SELECT key, token, joined_at, owner, timeout_until, coalesce(profile_json,''), profile_sig, profile_updated FROM members ORDER BY joined_at`)
	if err != nil {
		return nil, err
	}
	var out []Member
	for rows.Next() {
		var m Member
		var o int
		rows.Scan(&m.Key, &m.Token, &m.JoinedAt, &o, &m.TimeoutUntil, &m.Profile, &m.ProfileSig, &m.ProfileUpdated)
		m.Owner = o == 1
		out = append(out, m)
	}
	rows.Close()
	for i := range out {
		out[i].Roles = s.MemberRoles(out[i].Key)
	}
	return out, nil
}

func (s *Store) Member(k ed25519.PublicKey) (*Member, error) {
	var m Member
	var o int
	err := s.DB.QueryRow(`SELECT key, token, joined_at, owner, timeout_until, coalesce(profile_json,''), profile_sig, profile_updated FROM members WHERE key=?`, []byte(k)).
		Scan(&m.Key, &m.Token, &m.JoinedAt, &o, &m.TimeoutUntil, &m.Profile, &m.ProfileSig, &m.ProfileUpdated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.Owner = o == 1
	m.Roles = s.MemberRoles(k)
	return &m, nil
}

// Rekey moves a membership to a new key (Max 2026-11-25: personas were removed; a member who
// joined with a per-server persona key switches to their main identity). Roles, messages,
// reactions, uploads, mailboxes and everything else they own move along; the signed profile
// doesn't (it was signed by the old key: the client signs it again).
func (s *Store) Rekey(old, nw ed25519.PublicKey) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	o, n := []byte(old), []byte(nw)
	var exists int
	tx.QueryRow(`SELECT count(*) FROM members WHERE key=?`, n).Scan(&exists)
	if exists > 0 {
		return ErrExists
	}
	if _, err := tx.Exec(`INSERT INTO members(key, token, joined_at, owner, timeout_until) SELECT ?, ?, joined_at, owner, timeout_until FROM members WHERE key=?`, n, ident.AccountToken(nw), o); err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE member_roles SET key=? WHERE key=?`,
		`UPDATE messages SET author_key=? WHERE author_key=?`,
		`UPDATE OR IGNORE reactions SET author_key=? WHERE author_key=?`,
		`UPDATE files SET uploader_key=? WHERE uploader_key=?`,
		`UPDATE pins SET by_key=? WHERE by_key=?`,
		`UPDATE mailboxes SET owner_key=? WHERE owner_key=?`,
		`UPDATE prekeys SET owner_key=? WHERE owner_key=?`,
		`UPDATE OR IGNORE dm_cards SET owner_key=? WHERE owner_key=?`,
		`UPDATE OR IGNORE poll_votes SET voter_key=? WHERE voter_key=?`,
		`UPDATE events SET creator_key=? WHERE creator_key=?`,
		`UPDATE OR IGNORE event_rsvps SET member_key=? WHERE member_key=?`,
		`UPDATE invites SET created_by=? WHERE created_by=?`,
		`UPDATE emoji SET created_by=? WHERE created_by=?`,
		`UPDATE bans SET by_key=? WHERE by_key=?`,
	} {
		if _, err := tx.Exec(q, n, o); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM members WHERE key=?`, o); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrExists: the new key of a Rekey is already a member.
var ErrExists = errors.New("already a member")

// SetOwner makes a member a co-owner or takes it back; the last owner can't be removed.
func (s *Store) SetOwner(k ed25519.PublicKey, owner bool) error {
	if !owner {
		var n int
		s.DB.QueryRow(`SELECT count(*) FROM members WHERE owner=1 AND key<>?`, []byte(k)).Scan(&n)
		if n == 0 {
			return ErrLastOwner
		}
	}
	v := 0
	if owner {
		v = 1
	}
	_, err := s.DB.Exec(`UPDATE members SET owner=? WHERE key=?`, v, []byte(k))
	return err
}

// ErrLastOwner: a server always keeps at least one owner.
var ErrLastOwner = errors.New("a server needs at least one owner")

// OwnerKeys lists the owners.
func (s *Store) OwnerKeys() []ed25519.PublicKey {
	rows, err := s.DB.Query(`SELECT key FROM members WHERE owner=1`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ed25519.PublicKey
	for rows.Next() {
		var k []byte
		rows.Scan(&k)
		out = append(out, ed25519.PublicKey(k))
	}
	return out
}
