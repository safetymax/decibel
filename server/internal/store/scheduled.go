package store

import (
	"crypto/ed25519"
	"time"
)

// Scheduled is a message waiting to be sent later by its author ("Send later").
type Scheduled struct {
	ID        int64             `json:"id"`
	ChannelID int64             `json:"channel_id"`
	ThreadID  *int64            `json:"thread_id,omitempty"`
	Author    ed25519.PublicKey `json:"-"`
	Body      string            `json:"body"`
	SendAt    int64             `json:"send_at"`
	Sig       string            `json:"-"` // the writer's signature, stored with the message when it goes out
}

func (s *Store) Schedule(m Scheduled) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO scheduled(channel_id, thread_id, author, body, send_at, created_at, sig) VALUES(?,?,?,?,?,?,?)`,
		m.ChannelID, m.ThreadID, []byte(m.Author), m.Body, m.SendAt, time.Now().UnixMilli(), m.Sig)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) scheduledWhere(q string, args ...any) []Scheduled {
	rows, err := s.DB.Query(`SELECT id, channel_id, thread_id, author, body, send_at, sig FROM scheduled `+q, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []Scheduled{}
	for rows.Next() {
		var m Scheduled
		var a []byte
		rows.Scan(&m.ID, &m.ChannelID, &m.ThreadID, &a, &m.Body, &m.SendAt, &m.Sig)
		m.Author = ed25519.PublicKey(a)
		out = append(out, m)
	}
	return out
}

// ScheduledBy lists one member's waiting messages, soonest first.
func (s *Store) ScheduledBy(k ed25519.PublicKey) []Scheduled {
	return s.scheduledWhere(`WHERE author=? ORDER BY send_at, id`, []byte(k))
}

// ScheduledDue lists messages whose time has come.
func (s *Store) ScheduledDue(now int64) []Scheduled {
	return s.scheduledWhere(`WHERE send_at<=? ORDER BY send_at, id LIMIT 200`, now)
}

// Unschedule removes one (only the author's own when k is set).
func (s *Store) Unschedule(id int64, k ed25519.PublicKey) bool {
	q, args := `DELETE FROM scheduled WHERE id=?`, []any{id}
	if k != nil {
		q, args = q+` AND author=?`, append(args, []byte(k))
	}
	r, err := s.DB.Exec(q, args...)
	if err != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n > 0
}
