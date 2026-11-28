package store

import (
	"crypto/ed25519"
	"encoding/json"

	"decibel/internal/ident"
)

// Polls hang off a message (its body is the question). Votes are public, like reactions.
type Poll struct {
	Question string       `json:"question"`
	Options  []PollOption `json:"options"`
	Multi    bool         `json:"multi"`
	ClosesAt int64        `json:"closes_at"` // 0 = open until closed
	Voters   int          `json:"voters"`
}

type PollOption struct {
	Text   string   `json:"text"`
	Count  int      `json:"count"`
	Tokens []string `json:"tokens"`
}

func (s *Store) CreatePoll(messageID int64, question string, options []string, multi bool, closesAt int64) error {
	b, _ := json.Marshal(options)
	_, err := s.DB.Exec(`INSERT INTO polls(message_id, question, options, multi, closes_at) VALUES(?,?,?,?,?)`, messageID, question, string(b), multi, closesAt)
	return err
}

// Poll returns the poll on a message with its current results, or nil.
func (s *Store) Poll(messageID int64) *Poll {
	var p Poll
	var opts string
	if err := s.DB.QueryRow(`SELECT question, options, multi, closes_at FROM polls WHERE message_id=?`, messageID).Scan(&p.Question, &opts, &p.Multi, &p.ClosesAt); err != nil {
		return nil
	}
	var texts []string
	json.Unmarshal([]byte(opts), &texts)
	p.Options = make([]PollOption, len(texts))
	for i, t := range texts {
		p.Options[i] = PollOption{Text: t, Tokens: []string{}}
	}
	rows, err := s.DB.Query(`SELECT voter_key, option FROM poll_votes WHERE message_id=? ORDER BY rowid`, messageID)
	if err != nil {
		return &p
	}
	defer rows.Close()
	voters := map[string]bool{}
	for rows.Next() {
		var k []byte
		var o int
		rows.Scan(&k, &o)
		if o < 0 || o >= len(p.Options) {
			continue
		}
		t := ident.AccountToken(k)
		p.Options[o].Count++
		p.Options[o].Tokens = append(p.Options[o].Tokens, t)
		voters[t] = true
	}
	p.Voters = len(voters)
	return &p
}

// Vote replaces voter's choices on a poll (an empty list takes the vote back).
func (s *Store) Vote(messageID int64, voter ed25519.PublicKey, options []int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM poll_votes WHERE message_id=? AND voter_key=?`, messageID, []byte(voter)); err != nil {
		return err
	}
	for _, o := range options {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO poll_votes(message_id, voter_key, option) VALUES(?,?,?)`, messageID, []byte(voter), o); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ClosePoll(messageID int64) error {
	_, err := s.DB.Exec(`UPDATE polls SET closes_at=? WHERE message_id=?`, now(), messageID)
	return err
}
