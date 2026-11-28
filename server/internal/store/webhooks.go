package store

import (
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"errors"

	"decibel/internal/ident"
)

// Webhook posts messages into one channel from outside (Discord-compatible URL and JSON).
type Webhook struct {
	ID        string `json:"id"`
	ChannelID int64  `json:"channel_id"`
	Name      string `json:"name"`
	CreatedBy string `json:"created_by"`
	CreatedAt int64  `json:"created_at"`
	LastUsed  int64  `json:"last_used"`
}

func (s *Store) CreateWebhook(id string, channelID int64, name string, tokenHash []byte, by ed25519.PublicKey) error {
	_, err := s.DB.Exec(`INSERT INTO webhooks(id, channel_id, name, token_hash, created_by, created_at) VALUES(?,?,?,?,?,?)`, id, channelID, name, tokenHash, []byte(by), now())
	return err
}

func (s *Store) Webhooks() ([]Webhook, error) {
	rows, err := s.DB.Query(`SELECT id, channel_id, name, created_by, created_at, last_used FROM webhooks ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Webhook{}
	for rows.Next() {
		var w Webhook
		var by []byte
		rows.Scan(&w.ID, &w.ChannelID, &w.Name, &by, &w.CreatedAt, &w.LastUsed)
		w.CreatedBy = ident.AccountToken(by)
		out = append(out, w)
	}
	return out, nil
}

// WebhookFor returns the webhook when id and token match (token compared by hash).
func (s *Store) WebhookFor(id string, token []byte) (*Webhook, error) {
	var w Webhook
	var h []byte
	err := s.DB.QueryRow(`SELECT id, channel_id, name, token_hash FROM webhooks WHERE id=?`, id).Scan(&w.ID, &w.ChannelID, &w.Name, &h)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(token)
	if string(sum[:]) != string(h) {
		return nil, ErrNotFound
	}
	return &w, nil
}

func (s *Store) DeleteWebhook(id string) error {
	_, err := s.DB.Exec(`DELETE FROM webhooks WHERE id=?`, id)
	return err
}

func (s *Store) RenameWebhook(id, name string) error {
	_, err := s.DB.Exec(`UPDATE webhooks SET name=? WHERE id=?`, name, id)
	return err
}

// WebhookKey is the stand-in author key of a webhook's messages (not a member, never a valid identity).
func WebhookKey(id string) ed25519.PublicKey {
	h := sha256.Sum256([]byte("decibel-webhook:" + id))
	return ed25519.PublicKey(h[:])
}

// CreateWebhookMessage stores a message posted by a webhook under the given display name.
func (s *Store) CreateWebhookMessage(w *Webhook, name, body string) (*Message, error) {
	m, err := s.CreateMessage(w.ChannelID, WebhookKey(w.ID), body, nil, nil)
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.Exec(`UPDATE messages SET webhook=? WHERE id=?`, name, m.ID); err != nil {
		return nil, err
	}
	s.DB.Exec(`UPDATE webhooks SET last_used=? WHERE id=?`, now(), w.ID)
	m.Webhook = name
	return m, nil
}

// ErrNotFound: no such webhook (or a wrong token).
var ErrNotFound = errors.New("not found")
