package app

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestHiddenChannelSweep calls EVERY request type as a member who can't see a channel, aimed at that
// channel and its messages, and fails if the secret text comes back in any answer.
func TestHiddenChannelSweep(t *testing.T) {
	e := newEnv(t)
	bob := e.join(2)
	var c struct{ Channel struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "text", "name": "staff"})), &c)
	ch := c.Channel.ID
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": "1"}))
	const secret = "SECRET-TOKEN-8675309"
	var m struct{ Message struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": secret + " root"})), &m)
	id := m.Message.ID
	e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": secret + " reply", "reply_to": id})
	e.owner.Request("msg.send", map[string]any{"channel_id": ch, "thread_id": id, "body": secret + " thread"})
	e.owner.Request("pin.set", map[string]any{"id": id, "pinned": true})
	e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": secret + " poll", "poll": map[string]any{"question": secret + "?", "options": []string{"a", "b"}}})

	if r, _ := e.owner.Request("msg.history", map[string]any{"channel_id": ch}); !strings.Contains(string(r), secret) {
		t.Fatal("setup: the owner doesn't see the secret either")
	}
	args := []map[string]any{
		{"channel_id": ch},
		{"channel_id": ch, "id": id, "message_id": id, "thread_id": id, "root": id, "root_id": id, "before": id + 100, "after": 0, "around": id},
		{"id": id}, {"message_id": id}, {"ids": []int64{id, id + 1, id + 2, id + 3}},
		{"query": secret[:6], "q": secret[:6], "channel_id": ch},
		{"query": secret[:6], "q": secret[:6]},
	}
	methods := e.app.Hub.Methods()
	sort.Strings(methods)
	skip := map[string]bool{"server.leave": true, "member.leave": true, "member.rekey": true, "account.delete": true}
	leaks := []string{}
	for _, meth := range methods {
		if skip[meth] {
			continue
		}
		for _, a := range args {
			r, _ := bob.Request(meth, a)
			if strings.Contains(string(r), secret) {
				leaks = append(leaks, meth)
				break
			}
		}
	}
	// and nothing pushed to Bob while that ran
	for _, d := range bob.DrainPushes(300 * time.Millisecond) {
		if strings.Contains(string(d), secret) {
			leaks = append(leaks, "push: "+string(d)[:min(len(d), 120)])
			break
		}
	}
	if len(leaks) > 0 {
		t.Fatalf("hidden channel content reached a member without access via: %v", leaks)
	}
	t.Logf("swept %d request types", len(methods))
}
