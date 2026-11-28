package helperbot

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ParseWhen reads the start of a !remind argument: "10m", "2h", "1h30m", "3d", "90s", "in 20 minutes",
// "tomorrow", "tomorrow 9:00", "at 18:30", "18:30". Returns the time and the rest (the reminder text).
func ParseWhen(now time.Time, s string) (time.Time, string, error) {
	s = strings.TrimSpace(s)
	low := strings.ToLower(s)
	rest := func(n int) string { return strings.TrimSpace(s[n:]) }
	if strings.HasPrefix(low, "in ") {
		low, s = low[3:], s[3:]
	}
	// 1h30m, 10m, 2d, 45s
	if m := durRE.FindStringSubmatch(low); m != nil {
		var d time.Duration
		for _, p := range partRE.FindAllStringSubmatch(m[1], -1) {
			n, _ := strconv.Atoi(p[1])
			switch p[2][0] {
			case 's':
				d += time.Duration(n) * time.Second
			case 'm':
				d += time.Duration(n) * time.Minute
			case 'h':
				d += time.Duration(n) * time.Hour
			case 'd':
				d += time.Duration(n) * 24 * time.Hour
			case 'w':
				d += time.Duration(n) * 7 * 24 * time.Hour
			}
		}
		if d <= 0 {
			return time.Time{}, "", errors.New("when?")
		}
		return now.Add(d), rest(len(m[0])), nil
	}
	day := now
	n := 0
	if strings.HasPrefix(low, "tomorrow") {
		day = now.AddDate(0, 0, 1)
		n = len("tomorrow")
		low2 := strings.TrimSpace(low[n:])
		if m := clockRE.FindStringSubmatch(low2); m != nil {
			t, ok := clock(day, m)
			if !ok {
				return time.Time{}, "", errors.New("that time doesn't exist")
			}
			skip := len(low) - len(low2) + len(m[0])
			return t, rest(skip), nil
		}
		t := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, now.Location())
		return t, rest(n), nil
	}
	low2 := strings.TrimPrefix(low, "at ")
	if m := clockRE.FindStringSubmatch(low2); m != nil {
		t, ok := clock(now, m)
		if !ok {
			return time.Time{}, "", errors.New("that time doesn't exist")
		}
		if !t.After(now) {
			t = t.AddDate(0, 0, 1)
		}
		return t, rest(len(low) - len(low2) + len(m[0])), nil
	}
	return time.Time{}, "", errors.New("when? e.g. 10m, 2h, tomorrow 9:00, at 18:30")
}

var (
	durRE   = regexp.MustCompile(`^((?:\d{1,4}\s*(?:weeks?|w|days?|d|hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)\s*)+)(?:\s|$)`)
	partRE  = regexp.MustCompile(`(\d{1,4})\s*(w|d|h|m|s)`)
	clockRE = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*(am|pm)?(?:\s|$)`)
)

func clock(day time.Time, m []string) (time.Time, bool) {
	h, _ := strconv.Atoi(m[1])
	min := 0
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	} else if m[3] == "" {
		return time.Time{}, false // a bare number is not a time ("at 5" is ambiguous: say 5:00 or 5pm)
	}
	switch m[3] {
	case "pm":
		if h < 12 {
			h += 12
		}
	case "am":
		if h == 12 {
			h = 0
		}
	}
	if h > 23 || min > 59 {
		return time.Time{}, false
	}
	return time.Date(day.Year(), day.Month(), day.Day(), h, min, 0, 0, day.Location()), true
}
