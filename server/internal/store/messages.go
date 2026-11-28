package store

import (
	"crypto/sha256"
	"crypto/ed25519"
	"database/sql"
	"strings"

	"decibel/internal/ident"
)

type Attachment struct {
	Hash string `json:"hash"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Size int64  `json:"size"`
	// Kind is "voice" for a voice message recorded in the app (a WAV the client draws as a player).
	Kind string `json:"kind,omitempty"`
}

type Reaction struct {
	Emoji  string   `json:"emoji"`
	Count  int      `json:"count"`
	Tokens []string `json:"tokens"`
}

type Message struct {
	ID          int64        `json:"id"`
	ChannelID   int64        `json:"channel_id"`
	Author      string       `json:"author"`
	AuthorKey   []byte       `json:"-"`
	Body        string       `json:"body"`
	ReplyTo     *int64       `json:"reply_to"`
	CreatedAt   int64        `json:"created_at"`
	EditedAt    int64        `json:"edited_at"`
	Attachments []Attachment `json:"attachments"`
	Reactions   []Reaction   `json:"reactions"`
	Pinned      bool         `json:"pinned,omitempty"`
	Poll        *Poll        `json:"poll,omitempty"`
	// Webhook is the poster's name when a webhook sent it (the author is then not a member).
	Webhook string `json:"webhook,omitempty"`
	// ThreadID: this message is a reply inside the thread under that (top-level) message.
	ThreadID *int64 `json:"thread_id,omitempty"`
	// Origin: where an imported message came from ("discord"); empty for messages written here.
	Origin string `json:"origin,omitempty"`
	// Thread: on a top-level message that has a thread, how many replies and the newest one's time.
	Thread *ThreadInfo `json:"thread,omitempty"`
	// Buttons: a bot's buttons under the message (msg.press -> 'msg.pressed' to the bot).
	Buttons []Button `json:"buttons,omitempty"`
	// Sig: the writer's signature (msgsig stored form), checked by the server when it was sent.
	Sig string `json:"sig,omitempty"`
}

type ThreadInfo struct {
	Count  int   `json:"count"`
	LastAt int64 `json:"last_at"`
}

func (s *Store) CreateMessage(channelID int64, author ed25519.PublicKey, body string, replyTo *int64, atts []Attachment) (*Message, error) {
	return s.CreateMessageIn(channelID, nil, author, body, replyTo, atts)
}

// CreateMessageIn also takes the thread (root message id) the message belongs to, or nil.
func (s *Store) CreateMessageIn(channelID int64, threadID *int64, author ed25519.PublicKey, body string, replyTo *int64, atts []Attachment) (*Message, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	t := now()
	r, err := tx.Exec(`INSERT INTO messages(channel_id, author_key, body, reply_to, created_at, thread_id) VALUES(?,?,?,?,?,?)`, channelID, []byte(author), body, replyTo, t, threadID)
	if err != nil {
		return nil, err
	}
	id, _ := r.LastInsertId()
	for _, a := range atts {
		if _, err := tx.Exec(`INSERT INTO attachments(message_id, hash, name, mime, size, kind) VALUES(?,?,?,?,?,?)`, id, a.Hash, a.Name, a.Mime, a.Size, a.Kind); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if atts == nil {
		atts = []Attachment{}
	}
	return &Message{ID: id, ChannelID: channelID, Author: ident.AccountToken(author), AuthorKey: author, Body: body, ReplyTo: replyTo,
		CreatedAt: t, Attachments: atts, Reactions: []Reaction{}, ThreadID: threadID}, nil
}

const msgCols = `id, channel_id, author_key, body, reply_to, created_at, edited_at, webhook, thread_id, origin, sig`

func scanMsg(sc interface{ Scan(...any) error }) (*Message, error) {
	var m Message
	if err := sc.Scan(&m.ID, &m.ChannelID, &m.AuthorKey, &m.Body, &m.ReplyTo, &m.CreatedAt, &m.EditedAt, &m.Webhook, &m.ThreadID, &m.Origin, &m.Sig); err != nil {
		return nil, err
	}
	m.Author = ident.AccountToken(m.AuthorKey)
	return &m, nil
}

func (s *Store) Message(id int64) (*Message, error) {
	m, err := scanMsg(s.DB.QueryRow(`SELECT `+msgCols+` FROM messages WHERE id=? AND deleted=0`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.fill([]*Message{m})
	return m, nil
}

// History returns up to limit top-level messages before beforeID (0 = latest), newest first.
func (s *Store) History(channelID, beforeID int64, limit int) ([]*Message, error) {
	return s.history(`channel_id=? AND thread_id IS NULL`, channelID, beforeID, limit)
}

// ThreadHistory returns a thread's replies (under the root message), newest first.
func (s *Store) ThreadHistory(rootID, beforeID int64, limit int) ([]*Message, error) {
	return s.history(`thread_id=?`, rootID, beforeID, limit)
}

func (s *Store) history(where string, key, beforeID int64, limit int) ([]*Message, error) {
	if beforeID <= 0 {
		beforeID = 1<<62
	}
	rows, err := s.DB.Query(`SELECT `+msgCols+` FROM messages WHERE `+where+` AND id<? AND deleted=0 ORDER BY id DESC LIMIT ?`, key, beforeID, limit)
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

func (s *Store) fill(ms []*Message) {
	for _, m := range ms {
		if m.ThreadID == nil {
			var n int
			var last sql.NullInt64
			s.DB.QueryRow(`SELECT count(*), max(created_at) FROM messages WHERE thread_id=? AND deleted=0`, m.ID).Scan(&n, &last)
			if n > 0 {
				m.Thread = &ThreadInfo{Count: n, LastAt: last.Int64}
			}
		}
		m.Attachments = []Attachment{}
		rows, err := s.DB.Query(`SELECT hash, name, mime, size, kind FROM attachments WHERE message_id=?`, m.ID)
		if err == nil {
			for rows.Next() {
				var a Attachment
				rows.Scan(&a.Hash, &a.Name, &a.Mime, &a.Size, &a.Kind)
				m.Attachments = append(m.Attachments, a)
			}
			rows.Close()
		}
		m.Reactions = s.Reactions(m.ID)
		m.Pinned = s.IsPinned(m.ID)
		m.Poll = s.Poll(m.ID)
		m.Buttons = s.Buttons(m.ID)
	}
}

func (s *Store) Reactions(messageID int64) []Reaction {
	out := []Reaction{}
	rows, err := s.DB.Query(`SELECT emoji, author_key FROM reactions WHERE message_id=? ORDER BY rowid`, messageID)
	if err != nil {
		return out
	}
	defer rows.Close()
	idx := map[string]int{}
	for rows.Next() {
		var e string
		var k []byte
		rows.Scan(&e, &k)
		i, ok := idx[e]
		if !ok {
			i = len(out)
			idx[e] = i
			out = append(out, Reaction{Emoji: e})
		}
		out[i].Count++
		out[i].Tokens = append(out[i].Tokens, ident.AccountToken(k))
	}
	return out
}

// EditMessage changes the text; the old signature goes (SetMessageSig adds the edit's own).
func (s *Store) EditMessage(id int64, body string) error {
	_, err := s.DB.Exec(`UPDATE messages SET body=?, edited_at=?, sig='' WHERE id=?`, body, now(), id)
	return err
}

// SetMessageSig stores a checked signature (msgsig stored form).
func (s *Store) SetMessageSig(id int64, sig string) error {
	_, err := s.DB.Exec(`UPDATE messages SET sig=? WHERE id=?`, sig, id)
	return err
}

// ThreadReplyIDs lists the (not deleted) replies in the thread under root.
func (s *Store) ThreadReplyIDs(root int64) []int64 {
	rows, err := s.DB.Query(`SELECT id FROM messages WHERE thread_id=? AND deleted=0`, root)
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

func (s *Store) DeleteMessage(id int64) error {
	_, err := s.DB.Exec(`UPDATE messages SET deleted=1, body='' WHERE id=?`, id)
	if err == nil {
		s.DB.Exec(`DELETE FROM attachments WHERE message_id=?`, id)
		s.DB.Exec(`DELETE FROM reactions WHERE message_id=?`, id)
	}
	return err
}

// Purge deletes the newest count messages in a channel (optionally only by author) and returns their ids.
func (s *Store) Purge(channelID int64, author []byte, count int) ([]int64, error) {
	q := `SELECT id FROM messages WHERE channel_id=? AND deleted=0`
	args := []any{channelID}
	if author != nil {
		q += ` AND author_key=?`
		args = append(args, author)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, count)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		s.DeleteMessage(id)
	}
	return ids, nil
}

// ToggleReaction flips the reaction and returns whether it is now on.
func (s *Store) ToggleReaction(messageID int64, k ed25519.PublicKey, emoji string) (bool, error) {
	r, err := s.DB.Exec(`DELETE FROM reactions WHERE message_id=? AND author_key=? AND emoji=?`, messageID, []byte(k), emoji)
	if err != nil {
		return false, err
	}
	if n, _ := r.RowsAffected(); n > 0 {
		return false, nil
	}
	_, err = s.DB.Exec(`INSERT INTO reactions(message_id, author_key, emoji) VALUES(?,?,?)`, messageID, []byte(k), emoji)
	return err == nil, err
}

// PruneMessages hard-deletes messages older than cutoff (retention).
func (s *Store) PruneMessages(cutoffMs int64) (int64, error) {
	r, err := s.DB.Exec(`DELETE FROM messages WHERE created_at < ?`, cutoffMs)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func NormalizeBody(b string) string { return strings.TrimRight(b, " \t\r\n") }

// SaveEdit keeps the previous text of a message (only when the host keeps edit history).
func (s *Store) SaveEdit(id int64, oldBody string, at int64) error {
	_, err := s.DB.Exec(`INSERT INTO message_edits(message_id, body, at) VALUES(?,?,?)`, id, oldBody, at)
	return err
}

type Edit struct {
	Body string `json:"body"`
	At   int64  `json:"at"` // when this text was replaced
}

// Edits returns earlier versions of a message, oldest first.
func (s *Store) Edits(id int64) ([]Edit, error) {
	rows, err := s.DB.Query(`SELECT body, at FROM message_edits WHERE message_id=? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Edit{}
	for rows.Next() {
		var e Edit
		rows.Scan(&e.Body, &e.At)
		out = append(out, e)
	}
	return out, rows.Err()
}

// DropEdits removes a message's history (on delete).
func (s *Store) DropEdits(id int64) { s.DB.Exec(`DELETE FROM message_edits WHERE message_id=?`, id) }

// Mentions returns recent messages in the given channels that mention `tok` (an account token), reply
// to one of `me`'s messages, or (when everyone is set) use @everyone / @here. Newest first; the
// member's own messages are left out.
func (s *Store) Mentions(channels []int64, me []byte, tok string, everyone bool, beforeID int64, limit int) ([]*Message, error) {
	out := []*Message{}
	if len(channels) == 0 {
		return out, nil
	}
	if beforeID <= 0 {
		beforeID = 1 << 62
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(channels)), ",")
	args := []any{}
	for _, c := range channels {
		args = append(args, c)
	}
	cond := `instr(m.body, ?) > 0 OR m.reply_to IN (SELECT id FROM messages WHERE author_key=? AND deleted=0)`
	args = append(args, "<@"+tok+">", me)
	if everyone {
		cond += ` OR instr(m.body, '<@everyone>') > 0 OR instr(m.body, '<@here>') > 0`
	}
	args = append(args, me, beforeID, limit)
	rows, err := s.DB.Query(`SELECT `+prefixed("m.", msgCols)+` FROM messages m WHERE m.channel_id IN (`+ph+`) AND m.deleted=0 AND (`+cond+`) AND m.author_key<>? AND m.id<? ORDER BY m.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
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

func prefixed(p, cols string) string {
	parts := strings.Split(cols, ", ")
	for i := range parts {
		parts[i] = p + parts[i]
	}
	return strings.Join(parts, ", ")
}

// ImportKey is the stand-in author key for someone whose messages were imported (e.g. "discord:<user id>"):
// stable, so one person's messages group together, and never a real member's key.
func ImportKey(id string) ed25519.PublicKey {
	h := sha256.Sum256([]byte("decibel-import:" + id))
	return ed25519.PublicKey(h[:])
}

// ImportMessage stores an imported message with its original time and the author's name from
// there (shown like a webhook name, tagged with origin). No live push: importers refresh after.
func (s *Store) ImportMessage(channelID int64, author ed25519.PublicKey, name, origin, body string, replyTo *int64, createdAt int64, atts []Attachment) (int64, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	r, err := tx.Exec(`INSERT INTO messages(channel_id, author_key, body, reply_to, created_at, webhook, origin) VALUES(?,?,?,?,?,?,?)`, channelID, []byte(author), body, replyTo, createdAt, name, origin)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	for _, a := range atts {
		if _, err := tx.Exec(`INSERT INTO attachments(message_id, hash, name, mime, size, kind) VALUES(?,?,?,?,?,?)`, id, a.Hash, a.Name, a.Mime, a.Size, a.Kind); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// ChannelHasMessages: imports only fill empty channels (keeps ids in time order).
func (s *Store) ChannelHasMessages(channelID int64) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM (SELECT 1 FROM messages WHERE channel_id=? LIMIT 1)`, channelID).Scan(&n)
	return n > 0
}
