package app

import (
	"encoding/json"
	"testing"
	"time"
)

func TestReports(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	alice := e.join(3)
	bob := e.join(4)
	var out struct{ Message struct{ ID int64 } }
	json.Unmarshal(mustT(t)(bob.Request("msg.send", map[string]any{"channel_id": ch, "body": "rude thing"})), &out)
	sent := out.Message
	if sent.ID == 0 {
		t.Fatal("no message id")
	}
	if _, er := bob.Request("report.create", map[string]any{"message_id": sent.ID, "reason": "spam"}); er == nil {
		t.Fatal("reported own message")
	}
	if _, er := alice.Request("report.create", map[string]any{"message_id": sent.ID, "reason": "nope"}); er == nil {
		t.Fatal("bad reason accepted")
	}
	mustT(t)(alice.Request("report.create", map[string]any{"message_id": sent.ID, "reason": "harassment", "note": "again"}))
	if raw, ok := e.owner.Next("reports.count", 2*time.Second); !ok || string(raw) != `{"open":1}` {
		t.Fatalf("mods not told: %s %v", raw, ok)
	}
	// Members without Manage messages can't read the queue.
	if _, er := alice.Request("reports.list", map[string]any{}); er == nil {
		t.Fatal("member read reports")
	}
	var l struct {
		Reports []struct {
			Body, Reason, Note, Reporter string
			AuthorName                   string `json:"author_name"`
		}
		Open int
	}
	raw := mustT(t)(e.owner.Request("reports.list", map[string]any{}))
	json.Unmarshal(raw, &l)
	if l.Open != 1 || len(l.Reports) != 1 {
		t.Fatalf("list %s", raw)
	}
	// The evidence stays after the message is deleted.
	mustT(t)(e.owner.Request("msg.delete", map[string]any{"id": sent.ID}))
	mustT(t)(e.owner.Request("report.resolve", map[string]any{"message_id": sent.ID, "outcome": "removed", "note": "warned in DM"}))
	raw = mustT(t)(e.owner.Request("reports.list", map[string]any{"resolved": true}))
	var done struct {
		Reports []map[string]any
		Open    int
	}
	json.Unmarshal(raw, &done)
	if done.Open != 0 || len(done.Reports) != 1 || done.Reports[0]["body"] != "rude thing" || done.Reports[0]["outcome"] != "removed" {
		t.Fatalf("resolved %s", raw)
	}
	// Rate limit: 10 per hour.
	for i := 0; i < 12; i++ {
		m, _ := e.app.Store.CreateMessage(ch, bob.Pub(), "x", nil, nil)
		_, er := alice.Request("report.create", map[string]any{"message_id": m.ID, "reason": "spam"})
		if i >= 9 && er == nil {
			t.Fatalf("report %d not limited", i+1)
		}
	}
}
