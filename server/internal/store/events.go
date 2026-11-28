package store

import (
	"crypto/ed25519"

	"decibel/internal/ident"
)

// Scheduled events ("Gaming night, Friday 20:00 in Lounge") with RSVPs.
type Event struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	StartsAt    int64    `json:"starts_at"`
	EndsAt      int64    `json:"ends_at"`
	ChannelID   *int64   `json:"channel_id"`
	Creator     string   `json:"creator"`
	Going       []string `json:"going"`
}

func (s *Store) CreateEvent(e Event, creator ed25519.PublicKey) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO events(title, description, starts_at, ends_at, channel_id, creator_key, created_at) VALUES(?,?,?,?,?,?,?)`,
		e.Title, e.Description, e.StartsAt, e.EndsAt, e.ChannelID, []byte(creator), now())
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	// The creator is going.
	s.DB.Exec(`INSERT OR IGNORE INTO event_rsvps(event_id, member_key) VALUES(?,?)`, id, []byte(creator))
	return id, nil
}

// Events lists events that haven't ended more than keepMs ago, soonest first.
func (s *Store) Events(keepMs int64) []Event {
	t := now()
	rows, err := s.DB.Query(`SELECT id, title, description, starts_at, ends_at, channel_id, creator_key FROM events
		WHERE (CASE WHEN ends_at > 0 THEN ends_at ELSE starts_at + 3600000 END) > ? ORDER BY starts_at LIMIT 100`, t-keepMs)
	if err != nil {
		return []Event{}
	}
	out := []Event{}
	for rows.Next() {
		var e Event
		var k []byte
		rows.Scan(&e.ID, &e.Title, &e.Description, &e.StartsAt, &e.EndsAt, &e.ChannelID, &k)
		e.Creator = ident.AccountToken(k)
		out = append(out, e)
	}
	rows.Close()
	for i := range out {
		out[i].Going = []string{}
		r, err := s.DB.Query(`SELECT member_key FROM event_rsvps WHERE event_id=? ORDER BY rowid`, out[i].ID)
		if err != nil {
			continue
		}
		for r.Next() {
			var k []byte
			r.Scan(&k)
			out[i].Going = append(out[i].Going, ident.AccountToken(k))
		}
		r.Close()
	}
	return out
}

func (s *Store) EventCreator(id int64) ([]byte, bool) {
	var k []byte
	if err := s.DB.QueryRow(`SELECT creator_key FROM events WHERE id=?`, id).Scan(&k); err != nil {
		return nil, false
	}
	return k, true
}

func (s *Store) DeleteEvent(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM events WHERE id=?`, id)
	return err
}

func (s *Store) RSVP(id int64, member ed25519.PublicKey, going bool) error {
	if going {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO event_rsvps(event_id, member_key) VALUES(?,?)`, id, []byte(member))
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM event_rsvps WHERE event_id=? AND member_key=?`, id, []byte(member))
	return err
}

// CountEvents: upcoming events, and how many member created in the last hour (limits).
func (s *Store) CountEvents(member ed25519.PublicKey) (upcoming, lastHour int) {
	t := now()
	s.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE starts_at > ?`, t).Scan(&upcoming)
	s.DB.QueryRow(`SELECT COUNT(*) FROM events WHERE creator_key=? AND created_at > ?`, []byte(member), t-3600_000).Scan(&lastHour)
	return
}
