package app

// Scheduled messages ("Send later"): text only, up to 30 days ahead, 25 waiting per member. At the
// time, the server sends it as the author after checking everything again (still a member, may still
// write there, not timed out, AutoMod). If that fails, it is dropped and the author is told.

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"time"

	"decibel/internal/hub"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

const (
	scheduledMax     = 25
	scheduledMaxDays = 30
)

func (a *App) registerScheduled() {
	a.Hub.Register("scheduled.create", a.scheduledCreate)
	a.Hub.Register("scheduled.list", a.scheduledList)
	a.Hub.Register("scheduled.cancel", a.scheduledCancel)
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for range t.C {
			a.SendDue(time.Now())
		}
	}()
}

func (a *App) scheduledCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64  `json:"channel_id"`
		ThreadID  *int64 `json:"thread_id"`
		Body      string `json:"body"`
		Sig       string `json:"sig"` // signed like msg.send (checked when it goes out)
		SendAt    int64  `json:"send_at"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	ch, err := a.Store.Channel(req.ChannelID)
	if err != nil || (ch.Kind != "text" && ch.Kind != "voice" && ch.Kind != "forum") {
		return nil, proto.Err("not_found", "no such channel")
	}
	if err := a.need(s.Key(), ch.ID, perm.VIEW|perm.SEND); err != nil {
		return nil, err
	}
	now := time.Now()
	if req.SendAt < now.Add(time.Minute).UnixMilli() || req.SendAt > now.Add(scheduledMaxDays*24*time.Hour).UnixMilli() {
		return nil, proto.Err("bad_request", "pick a time between 1 minute and 30 days from now")
	}
	body, err := a.checkBody(req.Body)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(body) == "" {
		return nil, proto.Err("bad_request", "write something first")
	}
	if req.ThreadID != nil {
		root, _ := a.Store.Message(*req.ThreadID)
		if root == nil || root.ChannelID != ch.ID || root.ThreadID != nil {
			return nil, proto.Err("not_found", "no such thread")
		}
	}
	if len(a.Store.ScheduledBy(s.Key())) >= scheduledMax {
		return nil, proto.Err("bad_request", "you have 25 messages waiting already; send or cancel some first")
	}
	id, err := a.Store.Schedule(store.Scheduled{ChannelID: ch.ID, ThreadID: req.ThreadID, Author: s.Key(), Body: body, SendAt: req.SendAt, Sig: req.Sig})
	if err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "scheduled": a.Store.ScheduledBy(s.Key())}, nil
}

func (a *App) scheduledList(s *hub.Session, d json.RawMessage) (any, error) {
	return map[string]any{"scheduled": a.Store.ScheduledBy(s.Key())}, nil
}

func (a *App) scheduledCancel(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if !a.Store.Unschedule(req.ID, s.Key()) {
		return nil, proto.Err("not_found", "that message was already sent or cancelled")
	}
	return map[string]any{"scheduled": a.Store.ScheduledBy(s.Key())}, nil
}

// SendDue sends every scheduled message whose time has come (called every 10 s; tests call it).
func (a *App) SendDue(now time.Time) {
	for _, m := range a.Store.ScheduledDue(now.UnixMilli()) {
		if !a.Store.Unschedule(m.ID, nil) {
			continue // another tick got it
		}
		why := a.scheduledCheck(m)
		if why == "" {
			body := m.Body
			if a.Perms(m.Author, m.ChannelID)&perm.MENTION_EVERYONE == 0 {
				body = strings.NewReplacer("<@everyone>", "@everyone", "<@here>", "@here").Replace(body)
			}
			msg, err := a.Store.CreateMessageIn(m.ChannelID, m.ThreadID, m.Author, body, nil, nil)
			if err == nil {
				if m.Sig != "" && a.checkSig(m.Author, m.Sig, msg, false) {
					a.Store.SetMessageSig(msg.ID, m.Sig)
					msg.Sig = m.Sig
				}
				a.Hub.Broadcast(m.ChannelID, "msg.new", map[string]any{"message": msg})
				a.scheduledNotify(m.Author, m, "")
				continue
			}
			why = "the server could not save it"
		}
		a.Store.Audit(m.Author, "scheduled.dropped", why, "")
		a.scheduledNotify(m.Author, m, why)
	}
}

func (a *App) scheduledCheck(m store.Scheduled) string {
	if !a.Store.IsMember(m.Author) || a.Store.IsBanned(m.Author) {
		return "you are no longer a member"
	}
	if until := a.Store.TimeoutUntil(m.Author); until > time.Now().UnixMilli() {
		return "you were timed out at that time"
	}
	if ch, err := a.Store.Channel(m.ChannelID); err != nil || ch == nil {
		return "the channel is gone"
	}
	p := a.Perms(m.Author, m.ChannelID)
	if p&(perm.VIEW|perm.SEND) != perm.VIEW|perm.SEND {
		return "you can no longer write in that channel"
	}
	if p&perm.MANAGE_MESSAGES == 0 {
		if why := automodCheck(a.C().AutoMod, m.Body, a.Store.JoinedAt(m.Author), time.Now().UnixMilli()); why != "" {
			return why
		}
	}
	return ""
}

// scheduledNotify tells the author's open apps (sent, or dropped with the reason).
func (a *App) scheduledNotify(k ed25519.PublicKey, m store.Scheduled, why string) {
	for _, s := range a.Hub.SessionsFor(k) {
		s.Send("scheduled.done", map[string]any{"id": m.ID, "channel_id": m.ChannelID, "sent": why == "", "reason": why, "body": m.Body})
	}
}
