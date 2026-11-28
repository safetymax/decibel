package app

import (
	"encoding/json"
	"testing"
	"time"
)

// Send later: limits on the time, only the author lists/cancels, sent at the time as the author,
// dropped (not sent) when the author may no longer write there.
func TestScheduledMessages(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	soon := time.Now().Add(2 * time.Minute).UnixMilli()
	_, er := b.Request("scheduled.create", map[string]any{"channel_id": ch, "body": "hi", "send_at": time.Now().UnixMilli()})
	wantErr(t, er, "bad_request")
	_, er = b.Request("scheduled.create", map[string]any{"channel_id": ch, "body": "hi", "send_at": time.Now().Add(40 * 24 * time.Hour).UnixMilli()})
	wantErr(t, er, "bad_request")
	var r struct {
		ID        int64
		Scheduled []struct{ ID int64; Body string }
	}
	json.Unmarshal(mustT(t)(b.Request("scheduled.create", map[string]any{"channel_id": ch, "body": "game night in 1 hour", "send_at": soon})), &r)
	json.Unmarshal(mustT(t)(b.Request("scheduled.create", map[string]any{"channel_id": ch, "body": "second", "send_at": soon})), &r)
	if len(r.Scheduled) != 2 {
		t.Fatalf("list %+v", r)
	}
	// someone else can't cancel it; the owner sees nothing in their list
	_, er = e.owner.Request("scheduled.cancel", map[string]any{"id": r.ID})
	wantErr(t, er, "not_found")
	var other struct{ Scheduled []any }
	json.Unmarshal(mustT(t)(e.owner.Request("scheduled.list", nil)), &other)
	if len(other.Scheduled) != 0 {
		t.Fatal("others' scheduled messages leaked")
	}
	mustT(t)(b.Request("scheduled.cancel", map[string]any{"id": r.ID}))

	e.app.SendDue(time.Now()) // not due yet
	if n := countBody(e, ch, "game night in 1 hour"); n != 0 {
		t.Fatal("sent too early")
	}
	e.app.SendDue(time.UnixMilli(soon + 1))
	if countBody(e, ch, "game night in 1 hour") != 1 || countBody(e, ch, "second") != 0 {
		t.Fatal("wrong messages sent")
	}
	json.Unmarshal(mustT(t)(b.Request("scheduled.list", nil)), &r)
	if len(r.Scheduled) != 0 {
		t.Fatal("sent message still listed")
	}
	// banned in between: dropped, not sent
	mustT(t)(b.Request("scheduled.create", map[string]any{"channel_id": ch, "body": "after ban", "send_at": soon}))
	mustT(t)(e.owner.Request("mod.ban", map[string]any{"token": tok(b), "reason": "test"}))
	e.app.SendDue(time.UnixMilli(soon + 1))
	if countBody(e, ch, "after ban") != 0 {
		t.Fatal("banned member's scheduled message was sent")
	}
}

func countBody(e *env, ch int64, body string) int {
	ms, _ := e.app.Store.History(ch, 0, 100)
	n := 0
	for _, m := range ms {
		if m.Body == body {
			n++
		}
	}
	return n
}
