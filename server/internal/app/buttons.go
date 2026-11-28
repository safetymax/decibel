package app

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// Buttons under bot messages (developer docs: "Buttons"). Only members whose signed profile says
// "bot" may attach them; pressing one sends 'msg.pressed' to the bot's sessions, nobody else.

const maxButtons = 5

var buttonID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,32}$`)

var pressLimit boxLimiter

func (a *App) registerButtons() {
	a.Hub.Register("msg.press", a.msgPress)
	a.Hub.Register("voice.card", a.voiceCard)
}

// voiceCard: a bot in voice pins one of its own messages in that voice room's chat (0 = unpin).
func (a *App) voiceCard(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64 `json:"message_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if !a.Store.IsBot(s.Key()) {
		return nil, proto.Err("forbidden", "only bots can pin a card in voice")
	}
	tok := ident.AccountToken(s.Key())
	if a.Voice == nil || a.Voice.Channel(tok) == 0 {
		return nil, proto.Err("forbidden", "join a voice channel first")
	}
	if req.MessageID != 0 {
		m, _ := a.Store.Message(req.MessageID)
		if m == nil || m.Author != tok || m.ChannelID != a.Voice.Channel(tok) {
			return nil, proto.Err("not_found", "pin one of your own messages in this voice channel's chat")
		}
	}
	return nil, a.Voice.SetCard(tok, req.MessageID)
}

// checkButtons validates buttons from msg.send / msg.edit.
func (a *App) checkButtons(s *hub.Session, bs []store.Button) ([]store.Button, error) {
	if len(bs) == 0 {
		return nil, nil
	}
	if !a.Store.IsBot(s.Key()) {
		return nil, proto.Err("forbidden", "only bots can add buttons (profile \"bot\": true)")
	}
	if len(bs) > maxButtons {
		return nil, proto.Err("bad_request", "at most 5 buttons")
	}
	seen := map[string]bool{}
	out := make([]store.Button, 0, len(bs))
	for _, b := range bs {
		b.Label = strings.TrimSpace(b.Label)
		if !buttonID.MatchString(b.ID) || seen[b.ID] {
			return nil, proto.Err("bad_request", "button ids: 1-32 of A-Z a-z 0-9 _ . : -, unique")
		}
		if b.Label == "" && b.Icon == "" || utf8.RuneCountInString(b.Label) > 40 {
			return nil, proto.Err("bad_request", "a button needs a label (up to 40 characters) or an icon")
		}
		switch b.Style {
		case "", "secondary", "primary", "danger":
		default:
			return nil, proto.Err("bad_request", "button style: primary, secondary or danger")
		}
		if len(b.Icon) > 24 {
			b.Icon = ""
		}
		seen[b.ID] = true
		out = append(out, b)
	}
	return out, nil
}

func (a *App) msgPress(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MessageID int64  `json:"message_id"`
		Button    string `json:"button"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	m, _ := a.Store.Message(req.MessageID)
	if m == nil {
		return nil, proto.Err("not_found", "no such message")
	}
	if err := a.need(s.Key(), m.ChannelID, perm.VIEW); err != nil {
		return nil, err
	}
	found := false
	for _, b := range m.Buttons {
		found = found || b.ID == req.Button
	}
	if !found {
		return nil, proto.Err("not_found", "no such button")
	}
	if !pressLimit.allow("press:" + string(s.Key())) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "slow down a little", RetryMs: 5000}
	}
	ev := map[string]any{"message_id": m.ID, "channel_id": m.ChannelID, "button": req.Button, "by": ident.AccountToken(s.Key())}
	n := 0
	for _, bs := range a.Hub.SessionsFor(m.AuthorKey) {
		bs.Send("msg.pressed", ev)
		n++
	}
	if n == 0 {
		return nil, proto.Err("offline", "the bot is offline")
	}
	return nil, nil
}
