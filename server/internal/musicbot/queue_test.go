package musicbot

import (
	"strings"
	"testing"
)

func TestQueue(t *testing.T) {
	var q Queue
	if q.Advance() != nil {
		t.Fatal("empty queue gave a song")
	}
	q.Add([]Track{{ID: "a", Title: "A", Duration: 60}, {ID: "b", Title: "B", Duration: 125}, {ID: "c", Title: "C"}})
	if q.Advance().ID != "a" || len(q.Next) != 2 {
		t.Fatal("advance")
	}
	if r, ok := q.Remove(2); !ok || r.ID != "c" || len(q.Next) != 1 {
		t.Fatal("remove")
	}
	if _, ok := q.Remove(5); ok {
		t.Fatal("removed out of range")
	}
	txt := QueueText(&q, func(string) string { return "Max" })
	if !strings.Contains(txt, "Now playing:** A (1:00)") || !strings.Contains(txt, "1. B (2:05)") {
		t.Fatal(txt)
	}
	big := make([]Track, MaxQueue+5)
	if n := q.Add(big); n != MaxQueue-1 {
		t.Fatalf("added %d", n)
	}
	q.Clear()
	if q.Now != nil || len(q.Next) != 0 {
		t.Fatal("clear")
	}
}

func TestParseCommand(t *testing.T) {
	for in, want := range map[string]string{
		"!play never gonna":               "play|never gonna",
		"!p https://youtu.be/jNQXAC9IVRw": "play|https://youtu.be/jNQXAC9IVRw",
		"  !SKIP":                         "skip|",
		"!np":                             "nowplaying|",
		"!rm 3":                           "remove|3",
		"!dance":                          "",
		"play":                            "",
		"!":                               "",
	} {
		c, a, ok := ParseCommand(in, "!")
		got := ""
		if ok {
			got = c + "|" + a
		}
		if got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if Clock(3725) != "1:02:05" || Clock(0) != "live" {
		t.Fatal("clock")
	}
}
