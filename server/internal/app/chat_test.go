package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"decibel/internal/perm"

	"decibel/internal/ident"
)

type msg struct {
	ID        int64
	Body      string
	Author    string
	Reactions []struct {
		Emoji string
		Count int
	}
}

func TestSendAndHistoryOrder(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	b := e.join(2)
	for _, s := range []string{"one", "two", "three"} {
		mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": s}))
	}
	if d, ok := b.Next("msg.new", 2*time.Second); !ok || !strings.Contains(string(d), `"one"`) {
		t.Fatalf("member did not get msg.new: %s", d)
	}
	var h struct{ Messages []msg }
	json.Unmarshal(mustT(t)(b.Request("msg.history", map[string]any{"channel_id": ch, "limit": 2})), &h)
	if len(h.Messages) != 2 || h.Messages[0].Body != "three" || h.Messages[1].Body != "two" {
		t.Fatalf("history %+v", h.Messages)
	}
	if h.Messages[0].Author != ident.AccountToken(e.owner.Pub()) {
		t.Fatal("author token wrong")
	}
	json.Unmarshal(mustT(t)(b.Request("msg.history", map[string]any{"channel_id": ch, "before_id": h.Messages[1].ID})), &h)
	if len(h.Messages) < 1 || h.Messages[0].Body != "one" {
		t.Fatalf("paging %+v", h.Messages)
	}
}

func TestBodyTooLongRejected(t *testing.T) {
	e := newEnv(t)
	e.app.C().Limits.MaxMessageChars = 10
	_, er := e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": strings.Repeat("é", 11)})
	wantErr(t, er, "too_long")
	_, er = e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "   "})
	wantErr(t, er, "empty")
}

func TestEditByNonAuthorRejected(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "mine"})), &struct{ Message *msg }{&m})
	_, er := b.Request("msg.edit", map[string]any{"id": m.ID, "body": "hacked"})
	wantErr(t, er, "forbidden")
	_, er = b.Request("msg.delete", map[string]any{"id": m.ID})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("msg.edit", map[string]any{"id": m.ID, "body": "edited"}))
	if d, ok := b.Next("msg.edited", 2*time.Second); !ok || !strings.Contains(string(d), "edited") {
		t.Fatal("no msg.edited push")
	}
}

func TestReactToggleTwiceRemoves(t *testing.T) {
	e := newEnv(t)
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "hi"})), &struct{ Message *msg }{&m})
	var r struct{ Count int }
	json.Unmarshal(mustT(t)(e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": "🔥"})), &r)
	if r.Count != 1 {
		t.Fatalf("count %d", r.Count)
	}
	json.Unmarshal(mustT(t)(e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": "🔥"})), &r)
	if r.Count != 0 {
		t.Fatalf("count after second toggle %d", r.Count)
	}
	_, er := e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": ":nope:"})
	wantErr(t, er, "bad_emoji")
}

func TestCustomEmojiReaction(t *testing.T) {
	e := newEnv(t)
	f, err := e.app.Files.Put(e.owner.Pub(), strings.NewReader("\x89PNG\r\n\x1a\nfake"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	hash := f.Hash
	mustT(t)(e.owner.Request("emoji.create", map[string]any{"name": "pog", "hash": hash}))
	_, er := e.owner.Request("emoji.create", map[string]any{"name": "Bad Name", "hash": hash})
	wantErr(t, er, "bad_name")
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "hi"})), &struct{ Message *msg }{&m})
	mustT(t)(e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": ":pog:"}))
	b := e.join(2)
	_, er = b.Request("emoji.create", map[string]any{"name": "mine", "hash": hash})
	wantErr(t, er, "forbidden")
	if !strings.Contains(string(b.Welcome), `"pog"`) {
		t.Fatal("emoji not in welcome")
	}
}

func TestSlowmodeEnforced(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	mustT(t)(e.owner.Request("channel.update", map[string]any{"id": ch, "slowmode_sec": 30}))
	b := e.join(2)
	mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "a"}))
	_, er := b.Request("msg.send", map[string]any{"channel_id": ch, "body": "b"})
	wantErr(t, er, "slowmode")
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "owner bypasses"}))
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "owner bypasses"}))
}

func TestRateLimitBurstThenRejects(t *testing.T) {
	e := newEnv(t)
	e.app.C().Limits.NewMemberMinutes = 0
	e.app.Limiter.SetBurst(3)
	b := e.join(2)
	ch := e.firstChannel()
	for i := 0; i < 3; i++ {
		mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "x"}))
	}
	_, er := b.Request("msg.send", map[string]any{"channel_id": ch, "body": "x"})
	wantErr(t, er, "rate_limited")
	if er.RetryMs <= 0 {
		t.Fatal("no retry_ms")
	}
}

func TestNewMemberSlowerLimit(t *testing.T) {
	e := newEnv(t)
	e.app.Limiter.SetBurst(1)
	b := e.join(2)
	ch := e.firstChannel()
	mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "x"}))
	_, er := b.Request("msg.send", map[string]any{"channel_id": ch, "body": "x"})
	wantErr(t, er, "rate_limited")
	if er.RetryMs < 4000 { // new_member_msg_per_sec 0.2 -> ~5s
		t.Fatalf("retry %d, want new-member rate", er.RetryMs)
	}
}

func TestHiddenChannelNotBroadcast(t *testing.T) {
	e := newEnv(t)
	var c struct{ Channel struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"name": "staff", "kind": "text"})), &c)
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": c.Channel.ID, "role_id": 0, "allow": "0", "deny": "1"}))
	b := e.join(2)
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": c.Channel.ID, "body": "secret"}))
	if _, ok := b.Next("msg.new", 500*time.Millisecond); ok {
		t.Fatal("hidden channel message leaked")
	}
	_, er := b.Request("msg.history", map[string]any{"channel_id": c.Channel.ID})
	wantErr(t, er, "forbidden")
}

func TestWelcomeListsSelfOnline(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	var w struct{ Online []string }
	json.Unmarshal(b.Welcome, &w)
	found := map[string]bool{}
	for _, x := range w.Online {
		found[x] = true
	}
	if !found[ident.AccountToken(b.Pub())] || !found[ident.AccountToken(e.owner.Pub())] {
		t.Fatalf("online %v", w.Online)
	}
}

func TestTypingBroadcastNeedsSend(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	b := e.join(2)
	mustT(t)(b.Request("typing", map[string]any{"channel_id": ch}))
	if _, ok := e.owner.Next("typing", 2*time.Second); !ok {
		t.Fatal("owner did not see typing")
	}
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": u64(perm.SEND)}))
	_, er := b.Request("typing", map[string]any{"channel_id": ch})
	wantErr(t, er, "forbidden")
}

func TestEditHistoryOnlyWhenKept(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	var r struct{ Message struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "v1"})), &r)
	mustT(t)(e.owner.Request("msg.edit", map[string]any{"id": r.Message.ID, "body": "v2"}))
	var h struct{ Edits []struct{ Body string } }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.edits", map[string]any{"id": r.Message.ID})), &h)
	if len(h.Edits) != 0 {
		t.Fatal("history kept while off")
	}
	c := *e.app.C()
	c.Chat.KeepEditHistory = true
	e.app.cfg.Store(&c)
	mustT(t)(e.owner.Request("msg.edit", map[string]any{"id": r.Message.ID, "body": "v3"}))
	json.Unmarshal(mustT(t)(e.join(2).Request("msg.edits", map[string]any{"id": r.Message.ID})), &h)
	if len(h.Edits) != 1 || h.Edits[0].Body != "v2" {
		t.Fatalf("history %+v", h)
	}
}

// The built-in moth reactions (:moth-hi: ...) work on every server without uploading anything;
// unknown moth names are refused like unknown custom emoji.
func TestMothReactions(t *testing.T) {
	e := newEnv(t)
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "hi"})), &struct{ Message *msg }{&m})
	for _, name := range MothReactions {
		var r struct{ Count int }
		json.Unmarshal(mustT(t)(e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": ":" + name + ":"})), &r)
		if r.Count != 1 {
			t.Fatalf("%s count %d", name, r.Count)
		}
	}
	_, er := e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": ":moth-nope:"})
	wantErr(t, er, "bad_emoji")
}

// Voice messages: one WAV attachment marked kind "voice"; the flag survives a reload of the history;
// anything else marked voice is refused.
func TestVoiceMessage(t *testing.T) {
	e := newEnv(t)
	wav := "RIFF\x24\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data\x00\x00\x00\x00"
	f, err := e.app.Files.Put(e.owner.Pub(), strings.NewReader(wav), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	png, _ := e.app.Files.Put(e.owner.Pub(), strings.NewReader("\x89PNG\r\n\x1a\nfake"), 1<<20)
	ch := e.firstChannel()
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "attachments": []map[string]any{{"hash": f.Hash, "name": "Voice message.wav", "kind": "voice"}}})), &struct{ Message *msg }{&m})
	_, er := e.owner.Request("msg.send", map[string]any{"channel_id": ch, "attachments": []map[string]any{{"hash": png.Hash, "name": "x.png", "kind": "voice"}}})
	wantErr(t, er, "bad_attachment")
	_, er = e.owner.Request("msg.send", map[string]any{"channel_id": ch, "attachments": []map[string]any{{"hash": f.Hash, "name": "a.wav", "kind": "voice"}, {"hash": png.Hash, "name": "x.png"}}})
	wantErr(t, er, "bad_attachment")
	got, _ := e.app.Store.Message(m.ID)
	if got == nil || len(got.Attachments) != 1 || got.Attachments[0].Kind != "voice" {
		t.Fatalf("voice flag lost: %+v", got)
	}
}
