package app

import (
	"encoding/json"
	"testing"
	"time"
)

type evView struct {
	ID       int64
	Title    string
	StartsAt int64 `json:"starts_at"`
	Creator  string
	Going    []string
}

func TestEventsLifecycle(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	start := time.Now().Add(2 * time.Hour).UnixMilli()
	var cr struct{ ID int64 }
	json.Unmarshal(mustT(t)(b.Request("event.create", map[string]any{"title": " Gaming night ", "starts_at": start})), &cr)
	raw, ok := e.owner.Next("events.update", 2*time.Second)
	if !ok {
		t.Fatal("no events.update")
	}
	var up struct{ Events []evView }
	json.Unmarshal(raw, &up)
	if len(up.Events) != 1 || up.Events[0].Title != "Gaming night" || up.Events[0].Creator != tok(b) || len(up.Events[0].Going) != 1 {
		t.Fatalf("%+v", up.Events)
	}
	mustT(t)(e.owner.Request("event.rsvp", map[string]any{"id": cr.ID, "going": true}))
	var l struct{ Events []evView }
	json.Unmarshal(mustT(t)(e.owner.Request("event.list", map[string]any{})), &l)
	if len(l.Events[0].Going) != 2 {
		t.Fatalf("rsvp %+v", l.Events)
	}
	mustT(t)(e.owner.Request("event.rsvp", map[string]any{"id": cr.ID, "going": false}))
	// Someone else can't delete it; the host can.
	c := e.join(3)
	_, er := c.Request("event.delete", map[string]any{"id": cr.ID})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("event.delete", map[string]any{"id": cr.ID}))
	json.Unmarshal(mustT(t)(c.Request("event.list", map[string]any{})), &l)
	if len(l.Events) != 0 {
		t.Fatalf("after delete %+v", l.Events)
	}
}

func TestEventValidationAndPermission(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	for _, ev := range []map[string]any{
		{"title": "", "starts_at": now.Add(time.Hour).UnixMilli()},
		{"title": "x", "starts_at": now.Add(-time.Hour).UnixMilli()},
		{"title": "x", "starts_at": now.Add(400 * 24 * time.Hour).UnixMilli()},
		{"title": "x", "starts_at": now.Add(time.Hour).UnixMilli(), "ends_at": now.UnixMilli()},
	} {
		_, er := e.owner.Request("event.create", ev)
		wantErr(t, er, "bad_request")
	}
	// @everyone has CREATE_EVENTS by default; a host can take it away.
	b := e.join(2)
	mustT(t)(e.owner.Request("role.update", map[string]any{"id": 0, "name": "@everyone", "perms": "12303"})) // VIEW|SEND|ATTACH|REACT + CONNECT|SPEAK, no CREATE_EVENTS
	_, er := b.Request("event.create", map[string]any{"title": "x", "starts_at": now.Add(time.Hour).UnixMilli()})
	wantErr(t, er, "forbidden")
}
