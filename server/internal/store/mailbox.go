package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"
)

// Mailbox is one sealed-DM inbox a member keeps on this server (one per friend, plus request/self boxes).
type Mailbox struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
	UsesLeft  int    `json:"uses_left"` // -1 = unlimited
	Stored    int64  `json:"stored"`    // bytes waiting
	Waiting   int    `json:"waiting"`   // envelopes waiting
}

type Envelope struct {
	ID         int64  `json:"id"`
	MailboxID  string `json:"mailbox_id"`
	MsgID      string `json:"msg_id"`
	Body       []byte `json:"-"`
	ReceivedAt int64  `json:"received_at"`
}

var (
	ErrNoMailbox   = errors.New("no such mailbox")
	ErrBadToken    = errors.New("token does not match")
	ErrMailboxFull = errors.New("mailbox full")
	ErrDuplicate   = errors.New("already delivered")
)

func TokenHash(token []byte) []byte { h := sha256.Sum256(token); return h[:] }

func randomID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// OpenMailbox creates a mailbox for owner that accepts deposits carrying the token with this hash.
func (s *Store) OpenMailbox(owner []byte, kind string, tokenHash []byte, expiresAt int64, uses int) (string, error) {
	id := randomID()
	_, err := s.DB.Exec(`INSERT INTO mailboxes(id, owner_key, token_hash, kind, created_at, expires_at, uses_left) VALUES(?,?,?,?,?,?,?)`,
		id, owner, tokenHash, kind, now(), expiresAt, uses)
	return id, err
}

func (s *Store) CloseMailbox(owner []byte, id string) error {
	r, err := s.DB.Exec(`DELETE FROM mailboxes WHERE id=? AND owner_key=?`, id, owner)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNoMailbox
	}
	return nil
}

func (s *Store) Mailboxes(owner []byte) ([]Mailbox, error) {
	rows, err := s.DB.Query(`SELECT m.id, m.kind, m.created_at, m.expires_at, m.uses_left, COALESCE(SUM(e.size),0), COUNT(e.id)
		FROM mailboxes m LEFT JOIN envelopes e ON e.mailbox_id=m.id WHERE m.owner_key=? GROUP BY m.id ORDER BY m.created_at`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Mailbox{}
	for rows.Next() {
		var m Mailbox
		rows.Scan(&m.ID, &m.Kind, &m.CreatedAt, &m.ExpiresAt, &m.UsesLeft, &m.Stored, &m.Waiting)
		out = append(out, m)
	}
	return out, rows.Err()
}

// MailboxOwners counts members that keep at least one mailbox here.
func (s *Store) MailboxOwners() int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(DISTINCT owner_key) FROM mailboxes`).Scan(&n)
	return n
}

func (s *Store) HasMailbox(owner []byte) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM mailboxes WHERE owner_key=?`, owner).Scan(&n)
	return n > 0
}

// CheckToken verifies a deposit token and returns the owner. Expired or used-up boxes refuse.
func (s *Store) CheckToken(id string, token []byte) (owner []byte, err error) {
	var hash []byte
	var exp int64
	var uses int
	err = s.DB.QueryRow(`SELECT owner_key, token_hash, expires_at, uses_left FROM mailboxes WHERE id=?`, id).Scan(&owner, &hash, &exp, &uses)
	if err == sql.ErrNoRows {
		return nil, ErrNoMailbox
	}
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(hash, TokenHash(token)) != 1 {
		return nil, ErrBadToken
	}
	if (exp > 0 && exp < now()) || uses == 0 {
		return nil, ErrNoMailbox
	}
	return owner, nil
}

// OwnerStored returns the bytes waiting in all of owner's mailboxes.
func (s *Store) OwnerStored(owner []byte) int64 {
	var n int64
	s.DB.QueryRow(`SELECT COALESCE(SUM(e.size),0) FROM envelopes e JOIN mailboxes m ON m.id=e.mailbox_id WHERE m.owner_key=?`, owner).Scan(&n)
	var b int64
	s.DB.QueryRow(`SELECT COALESCE(SUM(b.size),0) FROM dm_blobs b JOIN mailboxes m ON m.id=b.mailbox_id WHERE m.owner_key=?`, owner).Scan(&b)
	return n + b
}

// Deposit stores an envelope (idempotent per msg id). quota is the owner's byte limit.
func (s *Store) Deposit(id, msgID string, body []byte, owner []byte, quota int64) (*Envelope, error) {
	if s.OwnerStored(owner)+int64(len(body)) > quota {
		return nil, ErrMailboxFull
	}
	t := now()
	r, err := s.DB.Exec(`INSERT OR IGNORE INTO envelopes(mailbox_id, msg_id, body, size, received_at) VALUES(?,?,?,?,?)`, id, msgID, body, len(body), t)
	if err != nil {
		return nil, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil, ErrDuplicate
	}
	eid, _ := r.LastInsertId()
	s.DB.Exec(`UPDATE mailboxes SET uses_left=uses_left-1 WHERE id=? AND uses_left>0`, id)
	return &Envelope{ID: eid, MailboxID: id, MsgID: msgID, Body: body, ReceivedAt: t}, nil
}

// Fetch returns owner's envelopes after afterID (oldest first).
func (s *Store) Fetch(owner []byte, afterID int64, limit int) ([]Envelope, error) {
	rows, err := s.DB.Query(`SELECT e.id, e.mailbox_id, e.msg_id, e.body, e.received_at FROM envelopes e JOIN mailboxes m ON m.id=e.mailbox_id
		WHERE m.owner_key=? AND e.id>? ORDER BY e.id LIMIT ?`, owner, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Envelope{}
	for rows.Next() {
		var e Envelope
		rows.Scan(&e.ID, &e.MailboxID, &e.MsgID, &e.Body, &e.ReceivedAt)
		out = append(out, e)
	}
	return out, rows.Err()
}

// deviceActive: devices that fetched within this time count for "everyone acked".
const deviceActive = 30 * 24 * time.Hour

// SeenDevice records that a device of owner fetched mail (multi-device acks).
func (s *Store) SeenDevice(owner []byte, device string) {
	s.DB.Exec(`INSERT INTO mailbox_devices(owner_key, device, last_seen) VALUES(?,?,?) ON CONFLICT(owner_key, device) DO UPDATE SET last_seen=excluded.last_seen`, owner, device, now())
}

// ForgetDevice drops a removed device (its acks no longer count, its pre-keys go).
func (s *Store) ForgetDevice(owner []byte, device string) {
	s.DB.Exec(`DELETE FROM mailbox_devices WHERE owner_key=? AND device=?`, owner, device)
	s.DB.Exec(`DELETE FROM prekeys WHERE owner_key=? AND device=?`, owner, device)
	s.DB.Exec(`DELETE FROM envelope_acks WHERE device=? AND envelope_id IN (SELECT e.id FROM envelopes e JOIN mailboxes m ON m.id=e.mailbox_id WHERE m.owner_key=?)`, device, owner)
	s.collectAcked(owner)
}

// FetchFor is Fetch for one device: only envelopes that device hasn't acked yet.
func (s *Store) FetchFor(owner []byte, device string, afterID int64, limit int) ([]Envelope, error) {
	rows, err := s.DB.Query(`SELECT e.id, e.mailbox_id, e.msg_id, e.body, e.received_at FROM envelopes e JOIN mailboxes m ON m.id=e.mailbox_id
		WHERE m.owner_key=? AND e.id>? AND NOT EXISTS (SELECT 1 FROM envelope_acks a WHERE a.envelope_id=e.id AND a.device=?) ORDER BY e.id LIMIT ?`, owner, afterID, device, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Envelope{}
	for rows.Next() {
		var e Envelope
		rows.Scan(&e.ID, &e.MailboxID, &e.MsgID, &e.Body, &e.ReceivedAt)
		out = append(out, e)
	}
	return out, rows.Err()
}

// AckFor records that one device has the envelopes; an envelope goes once every active device has it.
func (s *Store) AckFor(owner []byte, device string, ids []int64) error {
	for _, id := range ids {
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO envelope_acks(envelope_id, device) SELECT e.id, ? FROM envelopes e JOIN mailboxes m ON m.id=e.mailbox_id WHERE e.id=? AND m.owner_key=?`, device, id, owner); err != nil {
			return err
		}
	}
	s.collectAcked(owner)
	return nil
}

// collectAcked deletes owner's envelopes that every active device acked.
func (s *Store) collectAcked(owner []byte) {
	cut := now() - deviceActive.Milliseconds()
	s.DB.Exec(`DELETE FROM envelopes WHERE id IN (
		SELECT e.id FROM envelopes e JOIN mailboxes m ON m.id=e.mailbox_id WHERE m.owner_key=? AND EXISTS (SELECT 1 FROM envelope_acks a WHERE a.envelope_id=e.id)
		AND NOT EXISTS (SELECT 1 FROM mailbox_devices d WHERE d.owner_key=? AND d.last_seen>=? AND NOT EXISTS (SELECT 1 FROM envelope_acks a2 WHERE a2.envelope_id=e.id AND a2.device=d.device)))`, owner, owner, cut)
}

// Ack deletes owner's envelopes by id (clients that don't say which device they are).
func (s *Store) Ack(owner []byte, ids []int64) error {
	for _, id := range ids {
		if _, err := s.DB.Exec(`DELETE FROM envelopes WHERE id=? AND mailbox_id IN (SELECT id FROM mailboxes WHERE owner_key=?)`, id, owner); err != nil {
			return err
		}
	}
	return nil
}

// PruneEnvelopes deletes envelopes older than cutoff and expired/used-up mailboxes without waiting mail.
func (s *Store) PruneEnvelopes(cutoffMs int64) (int64, error) {
	r, err := s.DB.Exec(`DELETE FROM envelopes WHERE received_at < ?`, cutoffMs)
	if err != nil {
		return 0, err
	}
	s.DB.Exec(`DELETE FROM mailboxes WHERE ((expires_at > 0 AND expires_at < ?) OR uses_left = 0) AND id NOT IN (SELECT mailbox_id FROM envelopes) AND id NOT IN (SELECT mailbox_id FROM dm_blobs)`, now())
	return r.RowsAffected()
}

type PreKey struct {
	Device   string `json:"device"`
	KeyID    string `json:"key_id"`
	Key      []byte `json:"key"`
	Fallback bool   `json:"fallback"`
}

// PutPreKeys stores a device's one-time keys (and replaces its fallback key if given).
func (s *Store) PutPreKeys(owner []byte, keys []PreKey) error {
	for _, k := range keys {
		if k.Fallback {
			s.DB.Exec(`DELETE FROM prekeys WHERE owner_key=? AND device=? AND fallback=1`, owner, k.Device)
		}
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO prekeys(owner_key, device, key_id, key, fallback) VALUES(?,?,?,?,?)`, owner, k.Device, k.KeyID, k.Key, k.Fallback); err != nil {
			return err
		}
	}
	return nil
}

// CountPreKeys returns how many one-time keys are left for a device.
func (s *Store) CountPreKeys(owner []byte, device string) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM prekeys WHERE owner_key=? AND device=? AND fallback=0`, owner, device).Scan(&n)
	return n
}

// TakePreKey hands out one one-time key per device of owner (removing it), or the fallback key when none are left.
func (s *Store) TakePreKeys(owner []byte) ([]PreKey, error) {
	rows, err := s.DB.Query(`SELECT DISTINCT device FROM prekeys WHERE owner_key=?`, owner)
	if err != nil {
		return nil, err
	}
	var devices []string
	for rows.Next() {
		var d string
		rows.Scan(&d)
		devices = append(devices, d)
	}
	rows.Close()
	out := []PreKey{}
	for _, d := range devices {
		var k PreKey
		var id int64
		var fb int
		err := s.DB.QueryRow(`SELECT id, device, key_id, key, fallback FROM prekeys WHERE owner_key=? AND device=? ORDER BY fallback, id LIMIT 1`, owner, d).
			Scan(&id, &k.Device, &k.KeyID, &k.Key, &fb)
		if err != nil {
			continue
		}
		k.Fallback = fb == 1
		if !k.Fallback {
			s.DB.Exec(`DELETE FROM prekeys WHERE id=?`, id)
		}
		out = append(out, k)
	}
	return out, nil
}

// SetCard stores the owner's signed public DM card (device keys); the client signs it, the server only keeps it.
func (s *Store) SetCard(owner, card []byte) error {
	_, err := s.DB.Exec(`INSERT INTO dm_cards(owner_key, card, updated_at) VALUES(?,?,?) ON CONFLICT(owner_key) DO UPDATE SET card=excluded.card, updated_at=excluded.updated_at`, owner, card, now())
	return err
}

func (s *Store) Card(owner []byte) []byte {
	var c []byte
	s.DB.QueryRow(`SELECT card FROM dm_cards WHERE owner_key=?`, owner).Scan(&c)
	return c
}

// RequestBox returns the owner's open shared-server request mailbox ("" if they don't take requests here).
func (s *Store) RequestBox(owner []byte) string {
	var id string
	s.DB.QueryRow(`SELECT id FROM mailboxes WHERE owner_key=? AND kind='request' AND expires_at=0 AND uses_left=-1 ORDER BY created_at LIMIT 1`, owner).Scan(&id)
	return id
}
