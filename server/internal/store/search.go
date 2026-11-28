package store

import (
	"strings"
	"unicode"
)

// SearchQuery filters messages. Channels must already be limited to what the searcher may view.
type SearchQuery struct {
	Text     string
	Channels []int64
	Author   []byte // optional
	HasFile  bool
	HasLink  bool
	BeforeID int64 // paging: only older results
	Limit    int
}

// ftsQuery turns free text into a safe FTS5 query: every word must appear (prefix match on the last word).
func ftsQuery(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' })
	parts := make([]string, 0, len(words))
	for i, w := range words {
		if len(parts) >= 12 {
			break
		}
		q := `"` + strings.ReplaceAll(w, `"`, ``) + `"`
		if i == len(words)-1 {
			q += "*"
		}
		parts = append(parts, q)
	}
	return strings.Join(parts, " AND ")
}

// Search returns matching messages, newest first.
func (s *Store) Search(q SearchQuery) ([]*Message, error) {
	if len(q.Channels) == 0 {
		return []*Message{}, nil
	}
	if q.Limit <= 0 || q.Limit > 50 {
		q.Limit = 25
	}
	where := []string{"m.deleted=0"}
	args := []any{}
	from := "messages m"
	if fq := ftsQuery(q.Text); fq != "" {
		from = "messages_fts f JOIN messages m ON m.id=f.rowid"
		where = append(where, "messages_fts MATCH ?")
		args = append(args, fq)
	}
	ph := make([]string, len(q.Channels))
	for i, c := range q.Channels {
		ph[i] = "?"
		args = append(args, c)
	}
	where = append(where, "m.channel_id IN ("+strings.Join(ph, ",")+")")
	if q.Author != nil {
		where = append(where, "m.author_key=?")
		args = append(args, q.Author)
	}
	if q.HasFile {
		where = append(where, "EXISTS (SELECT 1 FROM attachments a WHERE a.message_id=m.id)")
	}
	if q.HasLink {
		where = append(where, "(m.body LIKE '%http://%' OR m.body LIKE '%https://%')")
	}
	if q.BeforeID > 0 {
		where = append(where, "m.id<?")
		args = append(args, q.BeforeID)
	}
	args = append(args, q.Limit)
	rows, err := s.DB.Query(`SELECT m.id, m.channel_id, m.author_key, m.body, m.reply_to, m.created_at, m.edited_at, m.webhook, m.thread_id, m.origin, m.sig FROM `+from+
		` WHERE `+strings.Join(where, " AND ")+` ORDER BY m.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	out := []*Message{}
	for rows.Next() {
		m, err := scanMsg(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	rows.Close()
	s.fill(out)
	return out, nil
}

// Pin marks a message as pinned (on = false unpins). Returns false if the channel is full.
func (s *Store) Pin(m *Message, by []byte, on bool, max int) (bool, error) {
	if !on {
		_, err := s.DB.Exec(`DELETE FROM pins WHERE message_id=?`, m.ID)
		return true, err
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM pins WHERE channel_id=?`, m.ChannelID).Scan(&n)
	if n >= max {
		return false, nil
	}
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO pins(message_id, channel_id, by_key, at) VALUES(?,?,?,?)`, m.ID, m.ChannelID, by, now())
	return true, err
}

// Pins returns a channel's pinned messages, newest pin first.
func (s *Store) Pins(channelID int64) ([]*Message, error) {
	rows, err := s.DB.Query(`SELECT m.id, m.channel_id, m.author_key, m.body, m.reply_to, m.created_at, m.edited_at, m.webhook, m.thread_id, m.origin, m.sig FROM pins p JOIN messages m ON m.id=p.message_id
		WHERE p.channel_id=? AND m.deleted=0 ORDER BY p.at DESC`, channelID)
	if err != nil {
		return nil, err
	}
	out := []*Message{}
	for rows.Next() {
		m, err := scanMsg(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	rows.Close()
	s.fill(out)
	return out, nil
}

// PinnedIDs returns which of the given message ids are pinned.
func (s *Store) IsPinned(id int64) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM pins WHERE message_id=?`, id).Scan(&n)
	return n > 0
}

// LastMessageIDs returns the newest message id per channel (for unread markers).
func (s *Store) LastMessageIDs() map[int64]int64 {
	out := map[int64]int64{}
	rows, err := s.DB.Query(`SELECT channel_id, MAX(id) FROM messages WHERE deleted=0 GROUP BY channel_id`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var c, id int64
		rows.Scan(&c, &id)
		out[c] = id
	}
	return out
}
