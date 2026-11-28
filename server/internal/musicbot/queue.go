package musicbot

import (
	"fmt"
	"strings"
)

// MaxQueue is the most songs waiting at once.
const MaxQueue = 100

// Queue is one room's music: what plays now and what comes next.
type Queue struct {
	Now    *Track
	Next   []Track
	Paused bool
}

// Add appends tracks (up to MaxQueue waiting) and says how many fit.
func (q *Queue) Add(ts []Track) int {
	n := 0
	for _, t := range ts {
		if len(q.Next) >= MaxQueue {
			break
		}
		q.Next = append(q.Next, t)
		n++
	}
	return n
}

// Advance moves to the next song (nil when the queue is empty).
func (q *Queue) Advance() *Track {
	q.Paused = false
	if len(q.Next) == 0 {
		q.Now = nil
		return nil
	}
	t := q.Next[0]
	q.Next = q.Next[1:]
	q.Now = &t
	return q.Now
}

// Remove takes out the n-th waiting song (1-based, as !queue shows them).
func (q *Queue) Remove(n int) (Track, bool) {
	if n < 1 || n > len(q.Next) {
		return Track{}, false
	}
	t := q.Next[n-1]
	q.Next = append(q.Next[:n-1:n-1], q.Next[n:]...)
	return t, true
}

func (q *Queue) Clear() { q.Now, q.Next, q.Paused = nil, nil, false }

// ParseCommand reads "!play some song" -> ("play", "some song"). Aliases map to the main name.
func ParseCommand(body, prefix string) (cmd, arg string, ok bool) {
	body = strings.TrimSpace(body)
	if !strings.HasPrefix(body, prefix) || len(body) == len(prefix) {
		return "", "", false
	}
	f := strings.SplitN(body[len(prefix):], " ", 2)
	cmd = strings.ToLower(f[0])
	if len(f) == 2 {
		arg = strings.TrimSpace(f[1])
	}
	switch cmd {
	case "p":
		cmd = "play"
	case "s", "next":
		cmd = "skip"
	case "q", "list":
		cmd = "queue"
	case "np", "now":
		cmd = "nowplaying"
	case "unpause", "continue":
		cmd = "resume"
	case "dc", "disconnect", "bye":
		cmd = "leave"
	case "rm":
		cmd = "remove"
	}
	switch cmd {
	case "play", "skip", "pause", "resume", "stop", "queue", "nowplaying", "leave", "remove", "clear", "help":
		return cmd, arg, true
	}
	return "", "", false
}

// Clock writes seconds as 3:05 or 1:02:03 ("live" for 0).
func Clock(s int) string {
	if s <= 0 {
		return "live"
	}
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// QueueText is the !queue answer.
func QueueText(q *Queue, name func(string) string) string {
	var b strings.Builder
	if q.Now != nil {
		state := "Now playing"
		if q.Paused {
			state = "Paused"
		}
		fmt.Fprintf(&b, "**%s:** %s (%s), asked for by %s\n", state, q.Now.Title, Clock(q.Now.Duration), name(q.Now.By))
	} else {
		b.WriteString("Nothing is playing.\n")
	}
	if len(q.Next) == 0 {
		b.WriteString("The queue is empty. Add songs with `!play` and a link or song name.")
		return b.String()
	}
	total := 0
	for i, t := range q.Next {
		total += t.Duration
		if i < 10 {
			fmt.Fprintf(&b, "%d. %s (%s)\n", i+1, t.Title, Clock(t.Duration))
		}
	}
	if len(q.Next) > 10 {
		fmt.Fprintf(&b, "…and %d more\n", len(q.Next)-10)
	}
	fmt.Fprintf(&b, "%d song%s waiting, %s in total.", len(q.Next), plural(len(q.Next)), Clock(total))
	return b.String()
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

const helpText = "**Music bot**: join a voice channel, then:\n" +
	"`!play <YouTube link or song name>` plays it or adds it to the queue (Spotify song links work too)\n" +
	"`!pause` · `!resume` · `!skip` · `!stop` (clears the queue)\n" +
	"`!queue` shows what's next · `!remove 2` takes song 2 out · `!nowplaying` · `!leave`\n" +
	"The buttons under the now-playing message do the same."
