package app

// AutoMod: the host's simple rules, checked before a message from a non-moderator is stored.

import (
	"regexp"
	"strings"
	"time"
	"unicode"

	"decibel/internal/config"
	"decibel/internal/hub"
	"decibel/internal/proto"
)

var (
	reLink    = regexp.MustCompile(`(?i)\b(https?://|www\.)\S+|\b[a-z0-9-]+\.(com|net|org|gg|io|de|ru|xyz|link|ly|me|co|tv)\b(/\S*)?`)
	reMention = regexp.MustCompile(`<@(db1-[a-z0-9]+)>`)
)

// automodCheck returns why the body breaks a rule ("" when it's fine). joinedAt in ms (0 = unknown).
func automodCheck(r config.AutoMod, body string, joinedAt, now int64) string {
	if w := blockedWord(r.Words, body); w != "" {
		return "This message contains a word this server doesn't allow."
	}
	if r.LinksNewMinutes > 0 && joinedAt > 0 && now-joinedAt < int64(r.LinksNewMinutes)*60_000 && reLink.MatchString(body) {
		return "New members can't post links here yet. Try again a little later."
	}
	if r.MaxMentions > 0 {
		seen := map[string]bool{}
		for _, m := range reMention.FindAllStringSubmatch(body, -1) {
			seen[m[1]] = true
		}
		if len(seen) > r.MaxMentions {
			return "This message mentions too many people at once."
		}
	}
	return ""
}

// blockedWord finds the first blocked word/phrase in the text, as whole words, ignoring case.
func blockedWord(words []string, body string) string {
	text := " " + fold(body) + " "
	for _, w := range words {
		f := strings.TrimSpace(fold(w))
		if f != "" && strings.Contains(text, " "+f+" ") {
			return w
		}
	}
	return ""
}

// fold: lower case, everything that isn't a letter or digit becomes one space.
func fold(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return b.String()
}

// automod checks a message from s (moderators skip it) and records blocks in the audit log.
func (a *App) automod(s *hub.Session, channelID int64, body string, privileged bool) error {
	if privileged {
		return nil
	}
	why := automodCheck(a.C().AutoMod, body, a.Store.JoinedAt(s.Key()), time.Now().UnixMilli())
	if why == "" {
		return nil
	}
	a.Store.Audit(s.Key(), "automod.block", why, "")
	return proto.Err("automod", why)
}
