package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestStatusDoNotDisturb(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mustT(t)(b.Request("status.set", map[string]any{"status": "dnd"}))
	ev, ok := e.owner.Next("status", 2*time.Second)
	if !ok || !strings.Contains(string(ev), `"status":"dnd"`) {
		t.Fatalf("no status push: %s", ev)
	}
	_, er := b.Request("status.set", map[string]any{"status": "invisible-ish"})
	wantErr(t, er, "bad_request")
	c := e.join(3)
	var w struct{ Statuses map[string]string }
	json.Unmarshal(c.Welcome, &w)
	if w.Statuses[tok(b)] != "dnd" {
		t.Fatalf("welcome statuses %v", w.Statuses)
	}
	b.Close()
	ev, ok = e.owner.Next("status", 3*time.Second)
	if !ok || !strings.Contains(string(ev), `"status":""`) {
		t.Fatalf("status not cleared on leave: %s", ev)
	}
}
