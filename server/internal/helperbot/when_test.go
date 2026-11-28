package helperbot

import (
	"testing"
	"time"
)

func TestParseWhen(t *testing.T) {
	now := time.Date(2026, 11, 26, 20, 0, 0, 0, time.UTC)
	for _, c := range []struct{ in, at, rest string }{
		{"10m feed the cat", "2026-11-26 20:10", "feed the cat"},
		{"in 2 hours call mom", "2026-11-26 22:00", "call mom"},
		{"1h30m pizza", "2026-11-26 21:30", "pizza"},
		{"3d renew", "2026-11-29 20:00", "renew"},
		{"tomorrow 9:00 standup", "2026-11-27 09:00", "standup"},
		{"tomorrow buy milk", "2026-11-27 09:00", "buy milk"},
		{"tomorrow 7pm raid", "2026-11-27 19:00", "raid"},
		{"at 18:30 dinner", "2026-11-27 18:30", "dinner"}, // already past today -> tomorrow
		{"21:15 game night", "2026-11-26 21:15", "game night"},
	} {
		at, rest, err := ParseWhen(now, c.in)
		if err != nil || at.Format("2006-01-02 15:04") != c.at || rest != c.rest {
			t.Errorf("%q -> %v %q %v (want %s %q)", c.in, at, rest, err, c.at, c.rest)
		}
	}
	for _, bad := range []string{"", "soon", "at 5 dinner", "25:00 x", "0m x"} {
		if _, _, err := ParseWhen(now, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
