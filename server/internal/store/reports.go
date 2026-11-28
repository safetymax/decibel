package store

import (
	"crypto/ed25519"

	"decibel/internal/ident"
)

// Report: a member flagged a message for the moderators. The text is copied, so the evidence stays
// after the message is deleted.
type Report struct {
	ID         int64  `json:"id"`
	MessageID  int64  `json:"message_id"`
	ChannelID  int64  `json:"channel_id"`
	Reporter   string `json:"reporter"`
	Author     string `json:"author"`
	AuthorName string `json:"author_name,omitempty"`
	Body       string `json:"body"`
	Reason     string `json:"reason"`
	Note       string `json:"note"`
	CreatedAt  int64  `json:"created_at"`
	ResolvedAt int64  `json:"resolved_at,omitempty"`
	ResolvedBy string `json:"resolved_by,omitempty"`
	Outcome    string `json:"outcome,omitempty"`
	ModNote    string `json:"mod_note,omitempty"`
}

func (s *Store) CreateReport(r Report, reporter, author ed25519.PublicKey) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO reports(message_id, channel_id, reporter_key, author_key, author_name, body, reason, note, created_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		r.MessageID, r.ChannelID, []byte(reporter), []byte(author), r.AuthorName, r.Body, r.Reason, r.Note, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// HasOpenReport: this reporter already has an open report on the message.
func (s *Store) HasOpenReport(messageID int64, reporter ed25519.PublicKey) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM reports WHERE message_id=? AND reporter_key=? AND resolved_at=0`, messageID, []byte(reporter)).Scan(&n)
	return n > 0
}

// ReportsSince counts a reporter's reports since a time (rate limit).
func (s *Store) ReportsSince(reporter ed25519.PublicKey, since int64) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM reports WHERE reporter_key=? AND created_at>=?`, []byte(reporter), since).Scan(&n)
	return n
}

func (s *Store) OpenReports() int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(DISTINCT message_id) FROM reports WHERE resolved_at=0`).Scan(&n)
	return n
}

// Reports lists open (or the latest resolved) reports, newest first.
func (s *Store) Reports(open bool, limit int) ([]Report, error) {
	q := `SELECT id, message_id, channel_id, reporter_key, author_key, author_name, body, reason, note, created_at, resolved_at, resolved_by, outcome, mod_note FROM reports WHERE `
	if open {
		q += `resolved_at=0 ORDER BY id DESC LIMIT ?`
	} else {
		q += `resolved_at>0 ORDER BY resolved_at DESC LIMIT ?`
	}
	rows, err := s.DB.Query(q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		var r Report
		var rep, au, by []byte
		if err := rows.Scan(&r.ID, &r.MessageID, &r.ChannelID, &rep, &au, &r.AuthorName, &r.Body, &r.Reason, &r.Note, &r.CreatedAt, &r.ResolvedAt, &by, &r.Outcome, &r.ModNote); err != nil {
			return nil, err
		}
		r.Reporter, r.Author = ident.AccountToken(rep), ident.AccountToken(au)
		if len(by) > 0 {
			r.ResolvedBy = ident.AccountToken(by)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ResolveReports closes every open report on a message.
func (s *Store) ResolveReports(messageID int64, by ed25519.PublicKey, outcome, note string) (int64, error) {
	r, err := s.DB.Exec(`UPDATE reports SET resolved_at=?, resolved_by=?, outcome=?, mod_note=? WHERE message_id=? AND resolved_at=0`, now(), []byte(by), outcome, note, messageID)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}
