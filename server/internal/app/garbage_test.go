package app

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"decibel/internal/hub"
)

// TestGarbageSweep sends odd values (nulls, negatives, huge numbers, wrong types, deep nesting, long
// text) to EVERY request type as the owner, who reaches the most code. No handler may panic or fail
// with an internal error; the server must still answer afterwards.
func TestGarbageSweep(t *testing.T) {
	hub.SetRequestRate(1e6, 1e6)
	defer hub.SetRequestRate(30, 15)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	e, voiceCh := voiceEnv(t)
	ch := e.firstChannel()
	long := strings.Repeat("ü<@everyone>", 150) // 40 keys of it (JSON-escaped) stay under the 256 KB frame limit
	deep := any("x")
	for i := 0; i < 200; i++ {
		deep = []any{deep}
	}
	keys := []string{"channel_id", "id", "message_id", "thread_id", "reply_to", "role_id", "token", "name", "body", "title", "kind", "options", "poll",
		"attachments", "allow", "deny", "perms", "position", "starts_at", "until", "doc", "sig", "code", "query", "emoji", "state", "patch", "buttons",
		"offer", "sdp", "answer", "candidate", "limit", "before_id", "max_uses", "items", "value", "settings", "parent_id", "user_limit", "app", "card"}
	vals := []any{nil, -1, 0, int64(1) << 62, 1e300, -1e300, "", long, true, []any{}, map[string]any{}, deep, []any{nil, -1, long}, map[string]any{"": nil, "x": deep}, ch, voiceCh, "db1-zzzz"}
	methods := e.app.Hub.Methods()
	sort.Strings(methods)
	// (channel.delete stays out so the channel the odd values point at keeps existing)
	skip := map[string]bool{"server.leave": true, "member.leave": true, "member.rekey": true, "account.delete": true, "channel.delete": true}
	internal := map[string]string{}
	lastSize := 0
	for _, meth := range methods {
		if skip[meth] {
			continue
		}
		for _, v := range vals {
			a := map[string]any{}
			for _, k := range keys {
				a[k] = v
			}
			for _, args := range []any{a, map[string]any{"channel_id": ch, "id": v}, v} {
				select {
				case code := <-e.owner.Closed:
					b, _ := json.Marshal(args)
					t.Fatalf("the server closed the owner's connection (code %d) at %s (this request: %d bytes, last: %d)", code, meth, len(b), lastSize)
				default:
				}
				lb, _ := json.Marshal(args)
				lastSize = len(lb)
				if _, er := e.owner.Request(meth, args); er != nil && er.Code == "internal" {
					internal[meth] = er.Msg
				}
			}
		}
	}
	time.Sleep(300 * time.Millisecond)
	if _, er := e.owner.Request("mentions.list", map[string]any{}); er != nil { // (the sweep may have deleted channels: owners can)
		t.Fatalf("server stopped answering: %v", er)
	}
	for _, line := range strings.Split(logs.String(), "\n") {
		if strings.Contains(line, "panic") {
			t.Errorf("handler panicked: %.300s", line)
		}
	}
	for m, msg := range internal {
		t.Errorf("%s: internal error (%s)", m, msg)
	}
}

// A frame over proto.MaxFrameBytes closes that connection; the server keeps serving others.
func TestOversizedFrameClosesConnection(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { recover() }()
		b.Request("msg.send", map[string]any{"channel_id": ch, "body": strings.Repeat("x", 300<<10)})
	}()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
	if _, er := e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "still here"}); er != nil {
		t.Fatalf("server stopped answering: %v", er)
	}
	if ms, _ := e.app.Store.History(ch, 1<<62, 5); len(ms) > 0 && len(ms[0].Body) > 1000 {
		t.Fatal("the oversized message was stored")
	}
}
