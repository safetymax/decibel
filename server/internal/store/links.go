package store

import (
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"strconv"
)

// Linked channels: a channel shared with one channel on another server (spec 2026-11-27 §3).

type Link struct {
	ID          int64  `json:"id"`
	ChannelID   int64  `json:"channel_id"`
	PeerBase    string `json:"peer_base"`
	PeerFP      string `json:"peer_fp"`
	PeerName    string `json:"peer_name"`
	PeerChannel string `json:"peer_channel"`
	OutSecret   string `json:"-"`
	CreatedAt   int64  `json:"created_at"`
	Muted       bool   `json:"muted"` // their messages are dropped here (ours still go out)
}

func hashSecret(s string) []byte { h := sha256.Sum256([]byte("decibel-link:" + s)); return h[:] }

// LinkKey: the author key of messages that came in over a link (not a member).
func LinkKey(linkID int64) ed25519.PublicKey {
	h := sha256.Sum256([]byte("decibel-link-author:" + strconv.FormatInt(linkID, 10)))
	return ed25519.PublicKey(h[:])
}

func (s *Store) AddLinkOffer(secret string, channelID, expiresAt int64) error {
	_, err := s.DB.Exec(`INSERT INTO link_offers(hash, channel_id, expires_at) VALUES(?,?,?)`, hashSecret(secret), channelID, expiresAt)
	return err
}

// TakeLinkOffer consumes a valid offer; 0 when unknown or expired.
func (s *Store) TakeLinkOffer(secret string) int64 {
	var ch, exp int64
	h := hashSecret(secret)
	if err := s.DB.QueryRow(`SELECT channel_id, expires_at FROM link_offers WHERE hash=?`, h).Scan(&ch, &exp); err != nil {
		return 0
	}
	s.DB.Exec(`DELETE FROM link_offers WHERE hash=?`, h)
	if exp < now() {
		return 0
	}
	return ch
}

// AddLink stores a link; inSecret is what the peer sends us (kept hashed), outSecret what we send.
func (s *Store) AddLink(l Link, inSecret string) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO links(channel_id, peer_base, peer_fp, peer_name, peer_channel, in_hash, out_secret, created_at) VALUES(?,?,?,?,?,?,?,?)`,
		l.ChannelID, l.PeerBase, l.PeerFP, l.PeerName, l.PeerChannel, hashSecret(inSecret), l.OutSecret, now())
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

const linkCols = `id, channel_id, peer_base, peer_fp, peer_name, peer_channel, out_secret, created_at, muted`

func scanLink(r interface{ Scan(...any) error }) (*Link, error) {
	var l Link
	if err := r.Scan(&l.ID, &l.ChannelID, &l.PeerBase, &l.PeerFP, &l.PeerName, &l.PeerChannel, &l.OutSecret, &l.CreatedAt, &l.Muted); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &l, nil
}

func (s *Store) LinkForChannel(channelID int64) *Link {
	l, _ := scanLink(s.DB.QueryRow(`SELECT `+linkCols+` FROM links WHERE channel_id=?`, channelID))
	return l
}

// LinkBySecret finds the link a peer's request belongs to.
func (s *Store) LinkBySecret(secret string) *Link {
	l, _ := scanLink(s.DB.QueryRow(`SELECT `+linkCols+` FROM links WHERE in_hash=?`, hashSecret(secret)))
	return l
}

func (s *Store) Links() ([]Link, error) {
	rows, err := s.DB.Query(`SELECT ` + linkCols + ` FROM links ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Link{}
	for rows.Next() {
		if l, err := scanLink(rows); err == nil && l != nil {
			out = append(out, *l)
		}
	}
	return out, rows.Err()
}

func (s *Store) RemoveLink(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM links WHERE id=?`, id)
	return err
}

func (s *Store) SetLinkMsg(linkID, ref, messageID int64) {
	s.DB.Exec(`INSERT OR REPLACE INTO link_msgs(link_id, ref, message_id) VALUES(?,?,?)`, linkID, ref, messageID)
}

// LinkRef: the peer's id for a message that came in over the link (0 = it was written here).
func (s *Store) LinkRef(linkID, messageID int64) int64 {
	var ref int64
	s.DB.QueryRow(`SELECT ref FROM link_msgs WHERE link_id=? AND message_id=?`, linkID, messageID).Scan(&ref)
	return ref
}

func (s *Store) LinkMsg(linkID, ref int64) int64 {
	var id int64
	s.DB.QueryRow(`SELECT message_id FROM link_msgs WHERE link_id=? AND ref=?`, linkID, ref).Scan(&id)
	return id
}

// Link outbox: messages waiting to reach the peer (kept across restarts).
func (s *Store) AddLinkOut(linkID int64, doc string) error {
	_, err := s.DB.Exec(`INSERT INTO link_outbox(link_id, doc, first_at) VALUES(?,?,?)`, linkID, doc, now())
	return err
}

// NextLinkOut: the oldest waiting message of a link (id 0 = none).
func (s *Store) NextLinkOut(linkID int64) (id int64, doc string, firstAt int64) {
	s.DB.QueryRow(`SELECT id, doc, first_at FROM link_outbox WHERE link_id=? ORDER BY id LIMIT 1`, linkID).Scan(&id, &doc, &firstAt)
	return
}

func (s *Store) DoneLinkOut(id int64) { s.DB.Exec(`DELETE FROM link_outbox WHERE id=?`, id) }

func (s *Store) UpdateLinkOut(id int64, doc string) { s.DB.Exec(`UPDATE link_outbox SET doc=? WHERE id=?`, doc, id) }

// LinksWithOutbox: links that have messages waiting (to restart their senders).
func (s *Store) LinksWithOutbox() []int64 {
	rows, err := s.DB.Query(`SELECT DISTINCT link_id FROM link_outbox`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

// SetLinkMuted: drop (true) or show again (false) what the other server sends.
func (s *Store) SetLinkMuted(id int64, muted bool) error {
	_, err := s.DB.Exec(`UPDATE links SET muted=? WHERE id=?`, muted, id)
	return err
}

func (s *Store) LinkByID(id int64) *Link {
	l, _ := scanLink(s.DB.QueryRow(`SELECT `+linkCols+` FROM links WHERE id=?`, id))
	return l
}
