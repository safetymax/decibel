package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestActivityRelayAndClear(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mustT(t)(b.Request("activity.set", map[string]any{"activity": map[string]any{"name": "  Valheim ", "state": strings.Repeat("x", 300), "party": []int{2, 4}}}))
	raw, ok := e.owner.Next("activity", 2*time.Second)
	if !ok {
		t.Fatal("no activity event")
	}
	var ev struct {
		Token    string
		Activity *Activity
	}
	json.Unmarshal(raw, &ev)
	if ev.Token != tok(b) || ev.Activity == nil || ev.Activity.Name != "Valheim" || len([]rune(ev.Activity.State)) != 128 || ev.Activity.Party[1] != 4 {
		t.Fatalf("%+v %+v", ev, ev.Activity)
	}
	// Too fast.
	_, er := b.Request("activity.set", map[string]any{"activity": nil})
	wantErr(t, er, "rate_limited")
	// A newcomer sees it in the welcome.
	c := e.join(3)
	var w struct{ Activities map[string]Activity }
	json.Unmarshal(c.Welcome, &w)
	if w.Activities[tok(b)].Name != "Valheim" {
		t.Fatalf("welcome %+v", w.Activities)
	}
	// Going offline clears it for everyone.
	b.Close()
	for {
		raw, ok = e.owner.Next("activity", 2*time.Second)
		if !ok {
			t.Fatal("activity not cleared on disconnect")
		}
		json.Unmarshal(raw, &ev)
		if ev.Token == tok(b) && ev.Activity == nil {
			break
		}
	}
}
