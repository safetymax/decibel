// Package helperbot is Decibel's built-in helper bot (admin panel > Bots): reminders, role buttons and a
// welcome message for new members. Like the music bot it is an ordinary member on its own server, connected
// through memory (internal/builtinbot), using only the public bot API.
package helperbot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"decibel/botkit"
	"decibel/internal/perm"
	"decibel/internal/profile"
	"decibel/internal/proto"
)

const (
	maxPerPerson = 20
	maxAhead     = 60 * 24 * time.Hour
)

type reminder struct {
	ID      int64  `json:"id"`
	Channel int64  `json:"channel"`
	Message int64  `json:"message"`
	By      string `json:"by"`
	At      int64  `json:"at"`
	Text    string `json:"text"`
}

type data struct {
	NextID    int64             `json:"next_id"`
	Reminders []reminder        `json:"reminders"`
	Welcome   *welcome          `json:"welcome,omitempty"`
	RoleMsgs  map[int64][]int64 `json:"role_msgs"` // message id -> role ids on its buttons
}

type welcome struct {
	Channel int64  `json:"channel"`
	Text    string `json:"text"`
}

type role struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Perms    string `json:"perms"`
	Position int    `json:"position"`
}

type member struct {
	Token   string  `json:"token"`
	Owner   bool    `json:"owner"`
	Roles   []int64 `json:"roles"`
	Profile string  `json:"profile"`
}

// Bot is one running helper bot.
type Bot struct {
	c    *botkit.Client
	file string
	name string

	mu       sync.Mutex
	d        data
	roles    map[int64]role
	members  map[string]member
	channels map[int64]string // id -> name (text channels)
	known    bool             // a welcome arrived (so new members can be told apart)
	status   string
}

func newBot(c *botkit.Client, file, name string) *Bot {
	b := &Bot{c: c, file: file, name: name, roles: map[int64]role{}, members: map[string]member{}, channels: map[int64]string{}, status: "starting"}
	b.load()
	return b
}

func (b *Bot) load() {
	b.d = data{RoleMsgs: map[int64][]int64{}}
	if raw, err := os.ReadFile(b.file); err == nil {
		json.Unmarshal(raw, &b.d)
	}
	if b.d.RoleMsgs == nil {
		b.d.RoleMsgs = map[int64][]int64{}
	}
}

// saveLocked writes the data file (b.mu held).
func (b *Bot) saveLocked() {
	raw, _ := json.MarshalIndent(b.d, "", " ")
	tmp := b.file + ".new"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		os.Rename(tmp, b.file)
	}
}

func (b *Bot) Status() string { b.mu.Lock(); defer b.mu.Unlock(); return b.status }

// onState reads a welcome (or state.refresh, the same shape): roles, members, channels.
func (b *Bot) onState(w json.RawMessage, first bool) {
	var s struct {
		Roles    []role   `json:"roles"`
		Members  []member `json:"members"`
		Channels []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"channels"`
	}
	if json.Unmarshal(w, &s) != nil {
		return
	}
	b.mu.Lock()
	b.roles = map[int64]role{}
	for _, r := range s.Roles {
		b.roles[r.ID] = r
	}
	if len(s.Members) > 0 {
		b.members = map[string]member{}
		for _, m := range s.Members {
			b.members[m.Token] = m
		}
	}
	b.channels = map[int64]string{}
	for _, c := range s.Channels {
		if c.Kind == "text" || c.Kind == "voice" || c.Kind == "forum" {
			b.channels[c.ID] = c.Name
		}
	}
	b.known = true
	b.status = fmt.Sprintf("online · %d reminders waiting", len(b.d.Reminders))
	b.mu.Unlock()
	if first {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := b.c.SetProfile(ctx, profile.Profile{Name: b.name, Accent: "#9db7d5", Status: "Type !help", Bot: true, Bio: "Decibel's helper: reminders (!remind), role buttons (!roles) and a welcome for new members."}); err != nil {
			log.Printf("helperbot: profile: %v", err)
		}
	}
}

// can reports whether a member holds a permission (owner and admins hold all).
func (b *Bot) can(tok string, bit uint64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	m, ok := b.members[tok]
	if !ok {
		return false
	}
	if m.Owner {
		return true
	}
	p := parsePerms(b.roles[0].Perms)
	for _, id := range m.Roles {
		p |= parsePerms(b.roles[id].Perms)
	}
	return p&perm.ADMIN != 0 || p&bit == bit
}

func parsePerms(s string) uint64 { n, _ := strconv.ParseUint(s, 10, 64); return n }

func nameIn(doc string) string {
	var p struct {
		Name string `json:"name"`
	}
	json.Unmarshal([]byte(doc), &p)
	return p.Name
}

func (b *Bot) onEvent(t string, d json.RawMessage) {
	switch t {
	case "state.refresh":
		b.onState(d, false)
	case "members.update":
		var u struct {
			Member  *member `json:"member"`
			Removed string  `json:"removed"`
		}
		if json.Unmarshal(d, &u) != nil {
			return
		}
		if u.Removed != "" {
			b.mu.Lock()
			delete(b.members, u.Removed)
			b.mu.Unlock()
			return
		}
		if u.Member == nil {
			return
		}
		b.mu.Lock()
		_, had := b.members[u.Member.Token]
		b.members[u.Member.Token] = *u.Member
		w, known := b.d.Welcome, b.known
		me := b.c.Token()
		b.mu.Unlock()
		if !had && known && w != nil && u.Member.Token != me {
			go b.send(w.Channel, 0, strings.ReplaceAll(w.Text, "{name}", "<@"+u.Member.Token+">"), nil)
		}
	case "msg.new":
		var m struct {
			Message struct {
				ID        int64  `json:"id"`
				ChannelID int64  `json:"channel_id"`
				Author    string `json:"author"`
				Body      string `json:"body"`
				Webhook   string `json:"webhook"`
			} `json:"message"`
		}
		if json.Unmarshal(d, &m) != nil || m.Message.Author == b.c.Token() || m.Message.Webhook != "" {
			return
		}
		body := strings.TrimSpace(m.Message.Body)
		if !strings.HasPrefix(body, "!") {
			return
		}
		cmd, arg, _ := strings.Cut(body[1:], " ")
		go b.command(m.Message.ChannelID, m.Message.ID, m.Message.Author, strings.ToLower(cmd), strings.TrimSpace(arg))
	case "msg.pressed":
		var p struct {
			MessageID int64  `json:"message_id"`
			ChannelID int64  `json:"channel_id"`
			Button    string `json:"button"`
			By        string `json:"by"`
		}
		if json.Unmarshal(d, &p) == nil {
			go b.press(p.ChannelID, p.MessageID, p.By, p.Button)
		}
	}
}

func (b *Bot) send(ch, replyTo int64, body string, buttons []map[string]any) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := map[string]any{"channel_id": ch, "body": body}
	if replyTo != 0 {
		req["reply_to"] = replyTo
	}
	if buttons != nil {
		req["buttons"] = buttons
	}
	r, err := b.c.Request(ctx, "msg.send", req)
	for try := 0; try < 3; try++ { // new members write slowly for their first minutes: wait and retry
		var pe *proto.Error
		if !errors.As(err, &pe) || pe.Code != "rate_limited" || pe.RetryMs <= 0 || pe.RetryMs > 8000 {
			break
		}
		time.Sleep(time.Duration(pe.RetryMs) * time.Millisecond)
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		r, err = b.c.Request(rctx, "msg.send", req)
		rcancel()
	}
	if err != nil {
		log.Printf("helperbot: send: %v", err)
		return 0, err
	}
	var out struct{ Message struct{ ID int64 } }
	json.Unmarshal(r, &out)
	return out.Message.ID, nil
}

const helpText = "**Helper**: \n" +
	"`!remind 10m stretch` · `!remind 2h call mom` · `!remind tomorrow 9:00 standup` · `!remind at 18:30 dinner`: I remind you here.\n" +
	"`!reminders` lists yours, `!forget 3` drops number 3.\n" +
	"`!roles Minecraft, Valheim` (Manage roles): a message with a button per role; pressing one gives or takes that role.\n" +
	"`!welcome #channel Welcome {name}!` (Manage server) greets new members; `!welcome off` stops it."

var chanRef = regexp.MustCompile(`^<#(\d+)>\s*`)

func (b *Bot) command(ch, msgID int64, by, cmd, arg string) {
	switch cmd {
	case "help":
		b.send(ch, msgID, helpText, nil)
	case "remind", "remindme":
		at, text, err := ParseWhen(time.Now(), arg)
		if err != nil || strings.TrimSpace(text) == "" {
			b.send(ch, msgID, "When, and what? For example `!remind 20m take the pizza out` or `!remind tomorrow 9:00 standup`.", nil)
			return
		}
		if time.Until(at) > maxAhead {
			b.send(ch, msgID, "That's too far ahead (60 days at most).", nil)
			return
		}
		b.mu.Lock()
		n := 0
		for _, r := range b.d.Reminders {
			if r.By == by {
				n++
			}
		}
		if n >= maxPerPerson {
			b.mu.Unlock()
			b.send(ch, msgID, fmt.Sprintf("You have %d reminders waiting already. `!reminders` lists them.", n), nil)
			return
		}
		b.d.NextID++
		b.d.Reminders = append(b.d.Reminders, reminder{ID: b.d.NextID, Channel: ch, Message: msgID, By: by, At: at.UnixMilli(), Text: text})
		b.saveLocked()
		b.mu.Unlock()
		b.send(ch, msgID, "Okay, I'll remind you "+describe(time.Now(), at)+".", nil)
	case "reminders":
		b.mu.Lock()
		var mine []reminder
		for _, r := range b.d.Reminders {
			if r.By == by {
				mine = append(mine, r)
			}
		}
		b.mu.Unlock()
		if len(mine) == 0 {
			b.send(ch, msgID, "You have no reminders waiting.", nil)
			return
		}
		sort.Slice(mine, func(i, j int) bool { return mine[i].At < mine[j].At })
		var sb strings.Builder
		for _, r := range mine {
			fmt.Fprintf(&sb, "%d. %s: %s\n", r.ID, describe(time.Now(), time.UnixMilli(r.At)), r.Text)
		}
		sb.WriteString("`!forget <number>` drops one.")
		b.send(ch, msgID, sb.String(), nil)
	case "forget":
		id, _ := strconv.ParseInt(strings.TrimPrefix(arg, "#"), 10, 64)
		b.mu.Lock()
		found := false
		for i, r := range b.d.Reminders {
			if r.ID == id && r.By == by {
				b.d.Reminders = append(b.d.Reminders[:i], b.d.Reminders[i+1:]...)
				found = true
				break
			}
		}
		if found {
			b.saveLocked()
		}
		b.mu.Unlock()
		if found {
			b.send(ch, msgID, "Dropped it.", nil)
		} else {
			b.send(ch, msgID, "I don't have that one. `!reminders` lists yours with their numbers.", nil)
		}
	case "roles":
		b.roleMessage(ch, msgID, by, arg)
	case "welcome":
		if !b.can(by, perm.MANAGE_SERVER) {
			b.send(ch, msgID, "Only people who can manage the server can set the welcome.", nil)
			return
		}
		if strings.EqualFold(arg, "off") {
			b.mu.Lock()
			b.d.Welcome = nil
			b.saveLocked()
			b.mu.Unlock()
			b.send(ch, msgID, "I won't greet new members any more.", nil)
			return
		}
		target, text := ch, arg
		if m := chanRef.FindStringSubmatch(arg); m != nil {
			target, _ = strconv.ParseInt(m[1], 10, 64)
			text = strings.TrimSpace(arg[len(m[0]):])
		}
		if text == "" {
			b.send(ch, msgID, "What should I say? For example `!welcome #general Welcome {name}! Say hi.`", nil)
			return
		}
		b.mu.Lock()
		b.d.Welcome = &welcome{Channel: target, Text: text}
		b.saveLocked()
		cname := b.channels[target]
		b.mu.Unlock()
		b.send(ch, msgID, fmt.Sprintf("New members will be greeted in #%s.", cname), nil)
	}
}

// roleMessage posts a message with one button per role ("!roles Minecraft, Valheim").
func (b *Bot) roleMessage(ch, msgID int64, by, arg string) {
	if !b.can(by, perm.MANAGE_ROLES) {
		b.send(ch, msgID, "Only people who can manage roles can make role buttons.", nil)
		return
	}
	var ids []int64
	var buttons []map[string]any
	var missing []string
	b.mu.Lock()
	for _, n := range strings.Split(arg, ",") {
		n = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(n), "@"))
		if n == "" {
			continue
		}
		found := false
		for _, r := range b.roles {
			if r.ID != 0 && strings.EqualFold(r.Name, n) {
				ids = append(ids, r.ID)
				buttons = append(buttons, map[string]any{"id": fmt.Sprintf("role:%d", r.ID), "label": r.Name})
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, n)
		}
	}
	b.mu.Unlock()
	if len(missing) > 0 {
		b.send(ch, msgID, "I can't find these roles: "+strings.Join(missing, ", ")+".", nil)
		return
	}
	if len(buttons) == 0 || len(buttons) > 5 {
		b.send(ch, msgID, "Name 1 to 5 roles, separated by commas: `!roles Minecraft, Valheim`.", nil)
		return
	}
	id, err := b.send(ch, 0, "**Pick your roles**: press a button to get that role, press it again to give it back.", buttons)
	if err != nil {
		b.send(ch, msgID, "That didn't work: "+err.Error(), nil)
		return
	}
	b.mu.Lock()
	b.d.RoleMsgs[id] = ids
	b.saveLocked()
	b.mu.Unlock()
}

func (b *Bot) press(ch, msgID int64, by, button string) {
	rid, err := strconv.ParseInt(strings.TrimPrefix(button, "role:"), 10, 64)
	if err != nil {
		return
	}
	b.mu.Lock()
	allowed := false
	for _, id := range b.d.RoleMsgs[msgID] {
		allowed = allowed || id == rid
	}
	has := false
	for _, id := range b.members[by].Roles {
		has = has || id == rid
	}
	rname := b.roles[rid].Name
	b.mu.Unlock()
	if !allowed {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := b.c.Request(ctx, "role.assign", map[string]any{"token": by, "role_id": rid, "on": !has}); err != nil {
		b.note(ch, "I couldn't change that role: give me the Manage roles permission and a role above "+rname+".")
		return
	}
	if has {
		b.note(ch, fmt.Sprintf("<@%s> gave back %s.", by, rname))
	} else {
		b.note(ch, fmt.Sprintf("<@%s> has %s now.", by, rname))
	}
}

// note posts a short message and removes it after 10 s (button feedback without clutter).
func (b *Bot) note(ch int64, text string) {
	id, err := b.send(ch, 0, text, nil)
	if err != nil || id == 0 {
		return
	}
	time.AfterFunc(10*time.Second, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		b.c.Request(ctx, "msg.delete", map[string]any{"id": id})
	})
}

// remindLoop sends reminders when they are due.
func (b *Bot) remindLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !b.c.Connected() {
			continue
		}
		now := time.Now().UnixMilli()
		b.mu.Lock()
		var due []reminder
		keep := b.d.Reminders[:0]
		for _, r := range b.d.Reminders {
			if r.At <= now {
				due = append(due, r)
			} else {
				keep = append(keep, r)
			}
		}
		b.d.Reminders = keep
		if len(due) > 0 {
			b.saveLocked()
			b.status = fmt.Sprintf("online · %d reminders waiting", len(keep))
		}
		b.mu.Unlock()
		for _, r := range due {
			late := ""
			if now-r.At > 10*60*1000 {
				late = " (late: I was offline)"
			}
			b.send(r.Channel, r.Message, fmt.Sprintf("<@%s> reminder%s: %s", r.By, late, r.Text), nil)
		}
	}
}

// describe says when, in words: "in 10 minutes", "today at 18:30", "tomorrow at 9:00", "on Mon 1 Dec at 9:00".
func describe(now, at time.Time) string {
	d := at.Sub(now)
	switch {
	case d < 90*time.Second:
		return "in a minute"
	case d < time.Hour:
		return fmt.Sprintf("in %d minutes", int(d.Round(time.Minute).Minutes()))
	case d < 3*time.Hour:
		h, m := int(d/time.Hour), int((d%time.Hour).Round(time.Minute).Minutes())
		if m == 0 {
			return fmt.Sprintf("in %d hour%s", h, map[bool]string{true: "s", false: ""}[h > 1])
		}
		return fmt.Sprintf("in %dh %dm", h, m)
	}
	y1, m1, d1 := now.Date()
	y2, m2, d2 := at.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return "today at " + at.Format("15:04")
	}
	if t := now.AddDate(0, 0, 1); t.Year() == y2 && t.Month() == m2 && t.Day() == d2 {
		return "tomorrow at " + at.Format("15:04")
	}
	return "on " + at.Format("Mon 2 Jan at 15:04")
}

var _ = filepath.Join
