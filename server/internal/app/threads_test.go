package app

import (
	"encoding/json"
	"testing"
)

func TestThreads(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	send := func(body string, thread int64) msg {
		var out struct{ Message msg }
		d := map[string]any{"channel_id": ch, "body": body}
		if thread != 0 {
			d["thread_id"] = thread
		}
		json.Unmarshal(mustT(t)(e.owner.Request("msg.send", d)), &out)
		return out.Message
	}
	type hist struct {
		Messages []struct {
			ID       int64
			Body     string
			ThreadID *int64 `json:"thread_id"`
			Thread   *struct{ Count int }
		}
	}
	history := func(d map[string]any) hist {
		var h hist
		json.Unmarshal(mustT(t)(e.owner.Request("msg.history", d)), &h)
		return h
	}
	root := send("raid plan?", 0)
	r1 := send("8pm", root.ID)
	r2 := send("I bring potions", root.ID)

	// Channel history: replies stay out, the root carries the count.
	for _, m := range history(map[string]any{"channel_id": ch}).Messages {
		if m.ThreadID != nil {
			t.Fatal("thread reply shows in the channel")
		}
		if m.ID == root.ID && (m.Thread == nil || m.Thread.Count != 2) {
			t.Fatalf("root thread info %+v", m.Thread)
		}
	}
	// Thread history, oldest last page order + paging.
	h := history(map[string]any{"channel_id": ch, "thread_id": root.ID})
	if len(h.Messages) != 2 || h.Messages[1].Body != "8pm" || *h.Messages[0].ThreadID != root.ID {
		t.Fatalf("thread history %+v", h.Messages)
	}
	if p := history(map[string]any{"channel_id": ch, "thread_id": root.ID, "before_id": r2.ID}); len(p.Messages) != 1 || p.Messages[0].ID != r1.ID {
		t.Fatalf("paging %+v", p.Messages)
	}

	// Refused: a thread inside a thread, a root that doesn't exist, a root from another channel, polls.
	for _, bad := range []map[string]any{
		{"channel_id": ch, "body": "x", "thread_id": r1.ID},
		{"channel_id": ch, "body": "x", "thread_id": 999999},
		{"channel_id": ch, "body": "x", "thread_id": root.ID, "poll": map[string]any{"question": "q", "options": []string{"a", "b"}}},
	} {
		if _, er := e.owner.Request("msg.send", bad); er == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	var chans struct{ Channels []struct{ ID int64; Kind string } }
	json.Unmarshal(e.owner.Welcome, &chans)
	var other int64
	for _, c := range chans.Channels {
		if c.Kind == "text" && c.ID != ch {
			other = c.ID
		}
	}
	if other != 0 {
		if _, er := e.owner.Request("msg.send", map[string]any{"channel_id": other, "body": "x", "thread_id": root.ID}); er == nil {
			t.Fatal("root from another channel accepted")
		}
		if _, er := e.owner.Request("msg.history", map[string]any{"channel_id": other, "thread_id": root.ID}); er == nil {
			t.Fatal("thread read through another channel")
		}
	}

	// Edit and react on a reply work like any message; the push carries thread_id.
	mustT(t)(e.owner.Request("msg.edit", map[string]any{"id": r1.ID, "body": "8:30pm"}))
	mustT(t)(e.owner.Request("react.toggle", map[string]any{"message_id": r1.ID, "emoji": "x"}))

	// Search finds replies (with their thread).
	var sr struct {
		Messages []struct {
			Body     string
			ThreadID *int64 `json:"thread_id"`
		}
	}
	json.Unmarshal(mustT(t)(e.owner.Request("msg.search", map[string]any{"query": "potions"})), &sr)
	if len(sr.Messages) != 1 || sr.Messages[0].ThreadID == nil || *sr.Messages[0].ThreadID != root.ID {
		t.Fatalf("search %+v", sr.Messages)
	}

	// Deleting a reply lowers the count; deleting the root deletes the whole thread.
	mustT(t)(e.owner.Request("msg.delete", map[string]any{"id": r2.ID}))
	for _, m := range history(map[string]any{"channel_id": ch}).Messages {
		if m.ID == root.ID && (m.Thread == nil || m.Thread.Count != 1) {
			t.Fatalf("count after delete %+v", m.Thread)
		}
	}
	mustT(t)(e.owner.Request("msg.delete", map[string]any{"id": root.ID}))
	if _, er := e.owner.Request("msg.history", map[string]any{"channel_id": ch, "thread_id": root.ID}); er == nil {
		t.Fatal("thread of a deleted root still readable")
	}
	if m, _ := e.app.Store.Message(r1.ID); m != nil {
		t.Fatal("reply survived the root's deletion")
	}
}

// Members without access to the channel can't read or post in its threads.
func TestThreadPermissions(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	var out struct{ Message msg }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "secret plan"})), &out)
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": "1"})) // @everyone: no VIEW
	b := e.join(2)
	_, er := b.Request("msg.history", map[string]any{"channel_id": ch, "thread_id": out.Message.ID})
	wantErr(t, er, "forbidden")
	_, er = b.Request("msg.send", map[string]any{"channel_id": ch, "body": "hi", "thread_id": out.Message.ID})
	wantErr(t, er, "forbidden")
}

// Voice channels have their own text chat (shown beside the call).
func TestVoiceChannelChat(t *testing.T) {
	e := newEnv(t)
	var out struct{ Channel struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "voice", "name": "Lounge 2"})), &out)
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": out.Channel.ID, "body": "link for the build: https://x.test"}))
	var h struct{ Messages []struct{ Body string } }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.history", map[string]any{"channel_id": out.Channel.ID})), &h)
	if len(h.Messages) != 1 {
		t.Fatalf("voice chat history %+v", h)
	}
}

// Forum channels: posts are top-level messages, replies are their threads.
func TestForumChannel(t *testing.T) {
	e := newEnv(t)
	var out struct{ Channel struct{ ID int64; Kind string } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "forum", "name": "ideas"})), &out)
	if out.Channel.Kind != "forum" {
		t.Fatalf("kind %q", out.Channel.Kind)
	}
	var post struct{ Message msg }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": out.Channel.ID, "body": "Soundboard\nWould be fun for raids"})), &post)
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": out.Channel.ID, "body": "+1", "thread_id": post.Message.ID}))
	var h struct {
		Messages []struct {
			Thread *struct{ Count int }
		}
	}
	json.Unmarshal(mustT(t)(e.owner.Request("msg.history", map[string]any{"channel_id": out.Channel.ID})), &h)
	if len(h.Messages) != 1 || h.Messages[0].Thread == nil || h.Messages[0].Thread.Count != 1 {
		t.Fatalf("forum history %+v", h.Messages)
	}
}
