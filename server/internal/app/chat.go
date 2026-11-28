package app

import (
	"crypto/ed25519"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/msgsig"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"

	"encoding/json"
)

var emojiNameRE = regexp.MustCompile(`^[a-z0-9_]{2,32}$`)

func (a *App) registerChat() {
	h := a.Hub
	h.Register("msg.send", a.msgSend)
	h.Register("msg.edit", a.msgEdit)
	a.registerDevTamper()
	h.Register("msg.delete", a.msgDelete)
	h.Register("msg.history", a.msgHistory)
	h.Register("react.toggle", a.reactToggle)
	h.Register("typing", a.typing)
	h.Register("msg.edits", a.msgEdits)
	h.Register("poll.vote", a.pollVote)
	h.Register("poll.close", a.pollClose)
}

// msgEdits returns a message's earlier versions (empty unless the host keeps edit history).
func (a *App) msgEdits(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, _ := a.Store.Message(req.ID)
	if m == nil || a.Perms(s.Key(), m.ChannelID)&perm.VIEW == 0 {
		return nil, proto.Err("not_found", "no such message")
	}
	es, err := a.Store.Edits(m.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"edits": es, "current": m.Body}, nil
}

// typing tells others in the channel that this member is typing (ephemeral, not stored).
func (a *App) typing(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), req.ChannelID, perm.VIEW|perm.SEND); err != nil {
		return nil, err
	}
	if m, _ := a.Store.Member(s.Key()); m != nil && m.TimeoutUntil > time.Now().UnixMilli() {
		return nil, nil
	}
	tok := ident.AccountToken(s.Key())
	a.Hub.Broadcast(req.ChannelID, "typing", map[string]any{"channel_id": req.ChannelID, "token": tok})
	return nil, nil
}

func (a *App) checkBody(body string) (string, error) {
	body = store.NormalizeBody(body)
	if strings.TrimSpace(body) == "" {
		return "", proto.Err("empty", "message is empty")
	}
	if utf8.RuneCountInString(body) > a.C().Limits.MaxMessageChars {
		return "", proto.Err("too_long", fmt.Sprintf("messages can be at most %d characters", a.C().Limits.MaxMessageChars))
	}
	return body, nil
}

func (a *App) msgSend(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID   int64    `json:"channel_id"`
		Body        string   `json:"body"`
		ReplyTo     *int64   `json:"reply_to"`
		Attachments []struct {
			Hash string `json:"hash"`
			Name string `json:"name"`
			Kind string `json:"kind"` // "voice" = a voice message recorded in the app
		} `json:"attachments"`
		Poll     *pollReq `json:"poll"`
		ThreadID *int64   `json:"thread_id"` // reply inside the thread under this top-level message
		Buttons  []store.Button `json:"buttons"` // bots only
		Sig      string         `json:"sig"`     // the writer's signature (msgsig), optional
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	buttons, err := a.checkButtons(s, req.Buttons)
	if err != nil {
		return nil, err
	}
	if req.Poll != nil {
		if err := req.Poll.check(); err != nil {
			return nil, err
		}
		req.Body = req.Poll.Question // the question is the message text (search, previews, replies)
		req.Attachments = nil
	}
	ch, err := a.Store.Channel(req.ChannelID)
	if err != nil || (ch.Kind != "text" && ch.Kind != "voice" && ch.Kind != "forum") {
		return nil, proto.Err("not_found", "no such channel")
	}
	bits := perm.VIEW | perm.SEND
	if len(req.Attachments) > 0 {
		bits |= perm.ATTACH
	}
	if err := a.need(s.Key(), ch.ID, bits); err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	body := req.Body
	if len(req.Attachments) == 0 || strings.TrimSpace(body) != "" {
		if body, err = a.checkBody(body); err != nil {
			return nil, err
		}
	}
	body = a.gateEveryone(s, ch.ID, body)
	if len(req.Attachments) > 10 {
		return nil, proto.Err("bad_request", "at most 10 attachments")
	}
	var atts []store.Attachment
	for _, at := range req.Attachments {
		f := a.Store.File(at.Hash)
		if f == nil {
			return nil, proto.Err("bad_attachment", "attachment not uploaded")
		}
		name := at.Name
		if name == "" || utf8.RuneCountInString(name) > 200 {
			name = "file"
		}
		kind := ""
		if at.Kind == "voice" {
			// a voice message is one WAV recording on its own (the client draws it as a player)
			if f.Mime != "audio/wave" || len(req.Attachments) != 1 {
				return nil, proto.Err("bad_attachment", "a voice message is one WAV recording")
			}
			kind = "voice"
		}
		atts = append(atts, store.Attachment{Hash: f.Hash, Name: name, Mime: f.Mime, Size: f.Size, Kind: kind})
	}
	if req.ThreadID != nil {
		root, _ := a.Store.Message(*req.ThreadID)
		if root == nil || root.ChannelID != ch.ID || root.ThreadID != nil {
			return nil, proto.Err("not_found", "no such thread")
		}
		if req.Poll != nil {
			return nil, proto.Err("bad_request", "polls go in the channel, not in threads")
		}
	}
	if req.ReplyTo != nil {
		if m, _ := a.Store.Message(*req.ReplyTo); m == nil || m.ChannelID != ch.ID {
			req.ReplyTo = nil
		}
	}
	privileged := a.Perms(s.Key(), ch.ID)&perm.MANAGE_MESSAGES != 0
	if !privileged {
		if err := a.rateCheck(s, ch); err != nil {
			return nil, err
		}
	}
	if err := a.automod(s, ch.ID, body, privileged); err != nil {
		return nil, err
	}
	m, err := a.Store.CreateMessageIn(ch.ID, req.ThreadID, s.Key(), body, req.ReplyTo, atts)
	if err != nil {
		return nil, err
	}
	if p := req.Poll; p != nil {
		var closes int64
		if p.Hours > 0 {
			closes = time.Now().Add(time.Duration(p.Hours) * time.Hour).UnixMilli()
		}
		if err := a.Store.CreatePoll(m.ID, p.Question, p.Options, p.Multi, closes); err != nil {
			return nil, err
		}
		m.Poll = a.Store.Poll(m.ID)
	}
	if len(buttons) > 0 {
		if err := a.Store.SetButtons(m.ID, buttons); err != nil {
			return nil, err
		}
		m.Buttons = buttons
	}
	out := map[string]any{"message": m}
	if req.Sig != "" {
		if a.checkSig(s.Key(), req.Sig, m, false) {
			a.Store.SetMessageSig(m.ID, req.Sig)
			m.Sig = req.Sig
		} else {
			out["sig"] = "dropped"
		}
	}
	a.Hub.Broadcast(ch.ID, "msg.new", map[string]any{"message": m})
	a.linkOut("new", m)
	return out, nil
}

func (a *App) notTimedOut(s *hub.Session) error {
	if until := a.Store.TimeoutUntil(s.Key()); until > time.Now().UnixMilli() {
		return &proto.Error{Code: "timed_out", Msg: "you are timed out", RetryMs: until - time.Now().UnixMilli()}
	}
	return nil
}

// MaxReactionKinds caps distinct reactions per message.
const MaxReactionKinds = 20

func (a *App) rateCheck(s *hub.Session, ch *store.Channel) error {
	k := string(s.Key())
	rate := a.C().Limits.MsgPerSec
	if _, builtin := a.builtinBots.Load(k); !builtin && time.Since(time.UnixMilli(a.Store.JoinedAt(s.Key()))) < time.Duration(a.C().Limits.NewMemberMinutes)*time.Minute {
		rate = a.C().Limits.NewMemberMsgPerSec
	}
	if ch.SlowmodeSec > 0 {
		a.slowMu.Lock()
		key := fmt.Sprint(ch.ID, "|", k)
		last := a.lastSent[key]
		wait := time.Duration(ch.SlowmodeSec)*time.Second - time.Since(last)
		if wait > 0 {
			a.slowMu.Unlock()
			return &proto.Error{Code: "slowmode", Msg: "slowmode is on in this channel", RetryMs: wait.Milliseconds()}
		}
		a.lastSent[key] = time.Now()
		a.slowMu.Unlock()
	}
	if ok, retry := a.Limiter.Allow(k, rate); !ok {
		return &proto.Error{Code: "rate_limited", Msg: "you're sending messages too fast", RetryMs: retry}
	}
	return nil
}

func (a *App) ownMessage(s *hub.Session, id int64, allowMod bool) (*store.Message, error) {
	m, _ := a.Store.Message(id)
	if m == nil || a.Perms(s.Key(), m.ChannelID)&perm.VIEW == 0 {
		return nil, proto.Err("not_found", "no such message")
	}
	if ident.AccountToken(s.Key()) == m.Author {
		return m, nil
	}
	if allowMod && a.Perms(s.Key(), m.ChannelID)&perm.MANAGE_MESSAGES != 0 {
		return m, nil
	}
	return nil, proto.Err("forbidden", "you can only change your own messages")
}

func (a *App) msgEdit(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID   int64  `json:"id"`
		Body string `json:"body"`
		// Buttons: bots only; left out = unchanged, [] = remove.
		Buttons *[]store.Button `json:"buttons"`
		Sig     string          `json:"sig"` // the edit's signature (msgsig, edit kind), optional
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, err := a.ownMessage(s, req.ID, false)
	if err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	body, err := a.checkBody(req.Body)
	if err != nil {
		return nil, err
	}
	body = a.gateEveryone(s, m.ChannelID, body)
	if err := a.automod(s, m.ChannelID, body, a.Perms(s.Key(), m.ChannelID)&perm.MANAGE_MESSAGES != 0); err != nil {
		return nil, err
	}
	if a.C().Chat.KeepEditHistory && body != m.Body {
		a.Store.SaveEdit(m.ID, m.Body, time.Now().UnixMilli())
	}
	if req.Buttons != nil {
		bs, err := a.checkButtons(s, *req.Buttons)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SetButtons(m.ID, bs); err != nil {
			return nil, err
		}
	}
	if err := a.Store.EditMessage(m.ID, body); err != nil {
		return nil, err
	}
	m, _ = a.Store.Message(m.ID)
	out := map[string]any{"message": m}
	if req.Sig != "" {
		if a.checkSig(s.Key(), req.Sig, m, true) {
			a.Store.SetMessageSig(m.ID, req.Sig)
			m.Sig = req.Sig
		} else {
			out["sig"] = "dropped"
		}
	}
	a.Hub.Broadcast(m.ChannelID, "msg.edited", map[string]any{"message": m})
	a.linkOut("edit", m)
	return out, nil
}

func (a *App) msgDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, err := a.ownMessage(s, req.ID, true)
	if err != nil {
		return nil, err
	}
	a.Store.DropEdits(m.ID) // deleting removes the history too
	if err := a.Store.DeleteMessage(m.ID); err != nil {
		return nil, err
	}
	if m.Author != ident.AccountToken(s.Key()) {
		a.Store.Audit(s.Key(), "msg.delete", m.Author, fmt.Sprintf("message %d in channel %d", m.ID, m.ChannelID))
	}
	a.Hub.Broadcast(m.ChannelID, "msg.deleted", map[string]any{"id": m.ID, "channel_id": m.ChannelID})
	a.linkOut("delete", m)
	// Deleting the message a thread started from deletes the thread (its replies would be unreachable).
	if m.ThreadID == nil {
		for _, id := range a.Store.ThreadReplyIDs(m.ID) {
			a.Store.DropEdits(id)
			if a.Store.DeleteMessage(id) == nil {
				a.Hub.Broadcast(m.ChannelID, "msg.deleted", map[string]any{"id": id, "channel_id": m.ChannelID})
			}
		}
	}
	return nil, nil
}

func (a *App) msgHistory(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ChannelID int64 `json:"channel_id"`
		BeforeID  int64 `json:"before_id"`
		Limit     int   `json:"limit"`
		ThreadID  int64 `json:"thread_id"` // a thread's replies instead of the channel
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), req.ChannelID, perm.VIEW); err != nil {
		return nil, err
	}
	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 50
	}
	var ms []*store.Message
	var err error
	if req.ThreadID > 0 {
		root, _ := a.Store.Message(req.ThreadID)
		if root == nil || root.ChannelID != req.ChannelID {
			return nil, proto.Err("not_found", "no such thread")
		}
		ms, err = a.Store.ThreadHistory(req.ThreadID, req.BeforeID, req.Limit)
	} else {
		ms, err = a.Store.History(req.ChannelID, req.BeforeID, req.Limit)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"messages": ms}, nil
}

// MothReactions are the built-in moth reactions, sent as ":moth-hi:" etc. Every client draws them
// from code (client/src/lib/mascot.ts), so they need no files. Custom emoji names can't contain '-',
// so these never collide with a server's own emoji. Keep in sync with client/src/lib/mothreact.ts.
var MothReactions = []string{"moth-hi", "moth-yay", "moth-listening", "moth-gaming", "moth-sleepy", "moth-hmm", "moth-ouch", "moth-lost"}

func (a *App) validEmoji(e string) bool {
	if strings.HasPrefix(e, ":") && strings.HasSuffix(e, ":") && len(e) > 2 {
		name := e[1 : len(e)-1]
		if slices.Contains(MothReactions, name) {
			return true
		}
		return emojiNameRE.MatchString(name) && a.Store.EmojiExists(name)
	}
	return len(e) >= 1 && len(e) <= 32 && utf8.ValidString(e) && !strings.ContainsAny(e, " \t\n:")
}

func (a *App) reactToggle(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64  `json:"message_id"`
		Emoji     string `json:"emoji"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, _ := a.Store.Message(req.MessageID)
	if m == nil {
		return nil, proto.Err("not_found", "no such message")
	}
	if err := a.need(s.Key(), m.ChannelID, perm.VIEW|perm.REACT); err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	if !a.validEmoji(req.Emoji) {
		return nil, proto.Err("bad_emoji", "unknown emoji")
	}
	existing := a.Store.Reactions(m.ID)
	isNew := true
	for _, r := range existing {
		if r.Emoji == req.Emoji {
			isNew = false
		}
	}
	if isNew && len(existing) >= MaxReactionKinds {
		return nil, proto.Err("too_many_reactions", fmt.Sprintf("a message can have at most %d different reactions", MaxReactionKinds))
	}
	if _, err := a.Store.ToggleReaction(m.ID, s.Key(), req.Emoji); err != nil {
		return nil, err
	}
	var upd store.Reaction
	upd.Emoji = req.Emoji
	upd.Tokens = []string{}
	for _, r := range a.Store.Reactions(m.ID) {
		if r.Emoji == req.Emoji {
			upd = r
		}
	}
	out := map[string]any{"message_id": m.ID, "channel_id": m.ChannelID, "emoji": upd.Emoji, "count": upd.Count, "tokens": upd.Tokens}
	a.Hub.Broadcast(m.ChannelID, "react.update", out)
	return out, nil
}

// ---- polls ----

type pollReq struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Multi    bool     `json:"multi"`
	Hours    int      `json:"hours"` // 0 = until closed
}

func (p *pollReq) check() error {
	p.Question = strings.TrimSpace(p.Question)
	if p.Question == "" || utf8.RuneCountInString(p.Question) > 300 {
		return proto.Err("bad_request", "the question must be 1 to 300 characters")
	}
	if len(p.Options) < 2 || len(p.Options) > 10 {
		return proto.Err("bad_request", "a poll needs 2 to 10 answers")
	}
	seen := map[string]bool{}
	for i, o := range p.Options {
		o = strings.TrimSpace(o)
		if o == "" || utf8.RuneCountInString(o) > 100 {
			return proto.Err("bad_request", "answers must be 1 to 100 characters")
		}
		if seen[strings.ToLower(o)] {
			return proto.Err("bad_request", "two answers are the same")
		}
		seen[strings.ToLower(o)] = true
		p.Options[i] = o
	}
	if p.Hours < 0 || p.Hours > 24*30 {
		return proto.Err("bad_request", "a poll can run up to 30 days")
	}
	return nil
}

// pollMessage loads a message with a poll the session may see.
func (a *App) pollMessage(s *hub.Session, id int64) (*store.Message, error) {
	m, _ := a.Store.Message(id)
	if m == nil || m.Poll == nil || !a.CanView(s.Key(), m.ChannelID) {
		return nil, proto.Err("not_found", "no such poll")
	}
	return m, nil
}

func (a *App) pollVote(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64 `json:"message_id"`
		Options   []int `json:"options"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, err := a.pollMessage(s, req.MessageID)
	if err != nil {
		return nil, err
	}
	if err := a.notTimedOut(s); err != nil {
		return nil, err
	}
	if m.Poll.ClosesAt > 0 && m.Poll.ClosesAt <= time.Now().UnixMilli() {
		return nil, proto.Err("poll_closed", "this poll is closed")
	}
	if len(req.Options) > 1 && !m.Poll.Multi {
		return nil, proto.Err("bad_request", "pick one answer")
	}
	for _, o := range req.Options {
		if o < 0 || o >= len(m.Poll.Options) {
			return nil, proto.Err("bad_request", "no such answer")
		}
	}
	if err := a.Store.Vote(m.ID, s.Key(), req.Options); err != nil {
		return nil, err
	}
	p := a.Store.Poll(m.ID)
	a.Hub.Broadcast(m.ChannelID, "poll.update", map[string]any{"message_id": m.ID, "channel_id": m.ChannelID, "poll": p})
	return map[string]any{"poll": p}, nil
}

func (a *App) pollClose(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64 `json:"message_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, err := a.pollMessage(s, req.MessageID)
	if err != nil {
		return nil, err
	}
	if m.Author != ident.AccountToken(s.Key()) && a.need(s.Key(), m.ChannelID, perm.MANAGE_MESSAGES) != nil {
		return nil, proto.Err("forbidden", "only the author or a moderator can close a poll")
	}
	if err := a.Store.ClosePoll(m.ID); err != nil {
		return nil, err
	}
	p := a.Store.Poll(m.ID)
	a.Hub.Broadcast(m.ChannelID, "poll.update", map[string]any{"message_id": m.ID, "channel_id": m.ChannelID, "poll": p})
	return map[string]any{"poll": p}, nil
}

// gateEveryone turns <@everyone> / <@here> into plain text unless the sender may notify the whole
// channel (MENTION_EVERYONE). Clients notify only for the tokens, so plain text pings nobody.
func (a *App) gateEveryone(s *hub.Session, channel int64, body string) string {
	if !strings.Contains(body, "<@everyone>") && !strings.Contains(body, "<@here>") {
		return body
	}
	if a.Perms(s.Key(), channel)&perm.MENTION_EVERYONE != 0 {
		return body
	}
	return strings.NewReplacer("<@everyone>", "@everyone", "<@here>", "@here").Replace(body)
}

// checkSig: sig is the writer's signature over the message as stored (msgsig).
func (a *App) checkSig(pub ed25519.PublicKey, sig string, m *store.Message, edit bool) bool {
	return msgsig.Check(pub, sig, MsgFields(a.FP, m, edit))
}

// MsgFields: what a signature covers for this stored message (Nonce/At come from the signature).
func MsgFields(fp string, m *store.Message, edit bool) msgsig.Fields {
	f := msgsig.Fields{Edit: edit, FP: fp, Channel: m.ChannelID, Body: m.Body}
	if m.ThreadID != nil {
		f.Thread = *m.ThreadID
	}
	if m.ReplyTo != nil {
		f.ReplyTo = *m.ReplyTo
	}
	for _, at := range m.Attachments {
		f.Hashes = append(f.Hashes, at.Hash)
	}
	return f
}

// registerDevTamper (only with --dev, owners): play a dishonest host for the signing tests. "change"
// rewrites a message's text keeping its signature; "forge" posts an unsigned message as another member.
func (a *App) registerDevTamper() {
	a.Hub.Register("dev.tamper", func(s *hub.Session, d json.RawMessage) (any, error) {
		if !a.Dev || !a.Store.IsOwner(s.Key()) {
			return nil, proto.Err("forbidden", "only in --dev, for owners")
		}
		var req struct {
			Op        string `json:"op"`
			ID        int64  `json:"id"`
			ChannelID int64  `json:"channel_id"`
			As        string `json:"as"`
			Body      string `json:"body"`
		}
		if err := parse(d, &req); err != nil {
			return nil, err
		}
		switch req.Op {
		case "change":
			if _, err := a.Store.DB.Exec(`UPDATE messages SET body=? WHERE id=?`, req.Body, req.ID); err != nil {
				return nil, err
			}
			m, _ := a.Store.Message(req.ID)
			if m != nil {
				a.Hub.Broadcast(m.ChannelID, "msg.edited", map[string]any{"message": m})
			}
		case "forge":
			pub, err := ident.ParseAccountToken(req.As)
			if err != nil {
				return nil, err
			}
			m, err := a.Store.CreateMessage(req.ChannelID, pub, req.Body, nil, nil)
			if err != nil {
				return nil, err
			}
			a.Hub.Broadcast(req.ChannelID, "msg.new", map[string]any{"message": m})
		default:
			return nil, proto.Err("bad_request", "op: change | forge")
		}
		return map[string]any{}, nil
	})
}
