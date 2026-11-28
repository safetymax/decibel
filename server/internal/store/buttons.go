package store

import "encoding/json"

// Button is a button under a bot's message; pressing it sends the bot a 'msg.pressed' event.
type Button struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Style: "primary" (accent), "secondary" (default) or "danger".
	Style string `json:"style,omitempty"`
	// Icon: optional client icon name (play, pause, ...); unknown names are ignored by clients.
	Icon string `json:"icon,omitempty"`
}

// SetButtons replaces a message's buttons (none = remove them).
func (s *Store) SetButtons(messageID int64, bs []Button) error {
	if len(bs) == 0 {
		_, err := s.DB.Exec(`DELETE FROM msg_buttons WHERE message_id=?`, messageID)
		return err
	}
	b, _ := json.Marshal(bs)
	_, err := s.DB.Exec(`INSERT INTO msg_buttons(message_id, doc) VALUES(?,?) ON CONFLICT(message_id) DO UPDATE SET doc=excluded.doc`, messageID, string(b))
	return err
}

func (s *Store) Buttons(messageID int64) []Button {
	var doc string
	if s.DB.QueryRow(`SELECT doc FROM msg_buttons WHERE message_id=?`, messageID).Scan(&doc) != nil {
		return nil
	}
	var bs []Button
	json.Unmarshal([]byte(doc), &bs)
	return bs
}
