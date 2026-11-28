package app

import (
	"encoding/json"
	"testing"

	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/perm"
)

func TestMentionsInbox(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	b := e.join(2)
	tokB := ident.AccountToken(b.Pub())
	send := func(c *hubtest.Client, ch int64, body string, extra map[string]any) int64 {
		req := map[string]any{"channel_id": ch, "body": body}
		for k, v := range extra {
			req[k] = v
		}
		var r struct{ Message struct{ ID int64 } }
		json.Unmarshal(mustT(t)(c.Request("msg.send", req)), &r)
		return r.Message.ID
	}
	r := mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "text", "name": "staff"}))
	var st struct{ Channel struct{ ID int64 } }
	json.Unmarshal(r, &st)
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": st.Channel.ID, "role_id": 0, "allow": "0", "deny": u64(perm.VIEW)}))

	mine := send(b, ch, "my question", nil)
	send(e.owner, ch, "unrelated", nil)
	send(e.owner, ch, "hi <@"+tokB+">", nil)
	send(e.owner, ch, "answer", map[string]any{"reply_to": mine})
	send(e.owner, ch, "<@everyone> game night", nil)
	send(e.owner, st.Channel.ID, "secret <@"+tokB+">", nil) // b can't see #staff
	send(b, ch, "me myself <@"+tokB+">", nil)                // own messages don't count

	var res struct {
		Messages []struct{ Body string }
		More     bool
	}
	json.Unmarshal(mustT(t)(b.Request("mentions.list", map[string]any{})), &res)
	got := []string{}
	for _, m := range res.Messages {
		got = append(got, m.Body)
	}
	want := []string{"<@everyone> game night", "answer", "hi <@" + tokB + ">"}
	if len(got) != len(want) {
		t.Fatalf("got %q want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	json.Unmarshal(mustT(t)(b.Request("mentions.list", map[string]any{"everyone": false, "limit": 1})), &res)
	if len(res.Messages) != 1 || res.Messages[0].Body != "answer" || !res.More {
		t.Fatalf("without everyone, limit 1: %+v", res)
	}
}
