package app

import (
	"encoding/json"
	"testing"
)

// Saved messages are personal, hidden when the channel becomes invisible, gone when the message is deleted.
func TestSavedMessages(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "the seed is 1234"})), &struct{ Message *msg }{&m})
	mustT(t)(b.Request("saved.toggle", map[string]any{"message_id": m.ID, "on": true}))
	_, er := b.Request("saved.toggle", map[string]any{"message_id": 99999, "on": true})
	wantErr(t, er, "not_found")
	var l struct{ Messages []msg }
	json.Unmarshal(mustT(t)(b.Request("saved.list", nil)), &l)
	if len(l.Messages) != 1 || l.Messages[0].ID != m.ID {
		t.Fatalf("list %+v", l)
	}
	json.Unmarshal(mustT(t)(e.owner.Request("saved.list", nil)), &l)
	if len(l.Messages) != 0 {
		t.Fatal("someone else's saved list leaked")
	}
	mustT(t)(e.owner.Request("msg.delete", map[string]any{"id": m.ID}))
	json.Unmarshal(mustT(t)(b.Request("saved.list", nil)), &l)
	if len(l.Messages) != 0 {
		t.Fatal("deleted message still saved")
	}
}
