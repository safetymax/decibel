package app

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/proto"
)

// dbSnapshot: every row of every table, as text (for before/after comparisons).
func dbSnapshot(t *testing.T, e *env) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	rows, err := e.app.Store.DB.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		rows.Scan(&n)
		tables = append(tables, n)
	}
	rows.Close()
	for _, tb := range tables {
		r, err := e.app.Store.DB.Query(`SELECT * FROM "` + tb + `"`)
		if err != nil {
			continue
		}
		cols, _ := r.Columns()
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			r.Scan(ptrs...)
			parts := make([]string, len(cols))
			for i, v := range vals {
				if b, ok := v.([]byte); ok {
					v = string(b)
				}
				parts[i] = fmt.Sprintf("%s=%v", cols[i], v)
			}
			out[tb] = append(out[tb], strings.Join(parts, " "))
		}
		r.Close()
		sort.Strings(out[tb])
	}
	return out
}

// TestMemberWriteSweep calls EVERY request type as a plain member, aimed at the owner's things (messages,
// channels of every kind, polls, events, wiki pages, roles, the owner's account, invites, webhooks), and
// checks the whole database afterwards: no existing row may change, and new rows only where members add
// their own things. `go test -run TestMemberWriteSweep -v` prints each request type's answers (SWEEP lines).
func TestMemberWriteSweep(t *testing.T) {
	hub.SetRequestRate(1e6, 1e6)
	defer hub.SetRequestRate(30, 15)
	e, voiceCh := voiceEnv(t)
	e.app.C().Voice.Soundboard = true
	ch := e.firstChannel()
	bob := e.join(2)
	ownerTok := ident.AccountToken(e.owner.Key.Public().(ed25519.PublicKey))
	id := func(r json.RawMessage, path ...string) int64 {
		var v any
		json.Unmarshal(r, &v)
		for _, p := range path {
			v = v.(map[string]any)[p]
		}
		return int64(v.(float64))
	}
	// The owner's world: channels of every kind, a message, a poll, an event, a wiki page, a role, invites, a webhook.
	chans := []int64{ch, voiceCh}
	for _, k := range []map[string]any{{"kind": "app", "name": "watch", "app": "watch"}, {"kind": "wiki", "name": "guide"}, {"kind": "voice", "name": "stage"}, {"kind": "forum", "name": "forum"}} {
		chans = append(chans, id(mustT(t)(e.owner.Request("channel.create", k)), "channel", "id"))
	}
	mustT(t)(e.owner.Request("channel.update", map[string]any{"id": chans[4], "stage": true}))
	msgID := id(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "owner text"})), "message", "id")
	pollID := id(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "poll": map[string]any{"question": "q?", "options": []string{"a", "b"}}})), "message", "id")
	evID := id(mustT(t)(e.owner.Request("event.create", map[string]any{"title": "Game night", "starts_at": time.Now().Add(time.Hour).UnixMilli()})), "id")
	pageID := id(mustT(t)(e.owner.Request("wiki.save", map[string]any{"channel_id": chans[3], "title": "Rules", "body": "be nice"})), "page", "id")
	roleID := id(mustT(t)(e.owner.Request("role.create", map[string]any{"name": "Mods", "position": 5, "perms": "8"})), "role", "id")
	mustT(t)(e.owner.Request("invite.create", map[string]any{"max_uses": 5}))
	e.owner.Request("webhook.create", map[string]any{"channel_id": ch, "name": "CI"})
	before := dbSnapshot(t, e)

	big := func(c, i int64) map[string]any {
		return map[string]any{
			"channel_id": c, "id": i, "message_id": i, "event_id": i, "page_id": i, "poll_id": i, "role_id": roleID, "token": ownerTok, "member": ownerTok, "target": ownerTok,
			"name": "pwned", "body": "pwned", "title": "pwned", "topic": "pwned", "reason": "spam", "kind": "text", "enabled": true, "on": true, "pinned": true,
			"allow": "18446744073709551615", "deny": "0", "perms": "18446744073709551615", "color": "#ff0000", "position": 1, "emoji": "x", "until": time.Now().Add(time.Hour).UnixMilli(),
			"minutes": 60, "seconds": 60, "share": true, "muted": true, "mode": "block", "value": true, "owner": true, "max_uses": 1, "hours": 1,
			"starts_at": time.Now().Add(2 * time.Hour).UnixMilli(), "option": 0, "options": []int{0}, "speaker": true, "state": map[string]any{"x": 1}, "patch": map[string]any{"x": 1},
		}
	}
	var variants []map[string]any
	for _, c := range chans {
		for _, i := range []int64{msgID, pollID, evID, pageID} {
			variants = append(variants, big(c, i))
		}
	}
	variants = append(variants, map[string]any{"token": ownerTok}, map[string]any{"role_id": roleID, "token": ownerTok, "on": true})
	methods := e.app.Hub.Methods()
	sort.Strings(methods)
	skip := map[string]bool{"server.leave": true, "member.leave": true, "member.rekey": true, "account.delete": true}
	sweepLog = map[string][]string{}
	defer func() { sweepLog = nil }()
	for _, meth := range methods {
		if skip[meth] {
			continue
		}
		for _, a := range variants {
			sweepCall(bob, meth, a)
		}
	}
	time.Sleep(300 * time.Millisecond)
	if testing.Verbose() {
		for _, meth := range methods {
			fmt.Printf("SWEEP %-28s %v\n", meth, dedupe(sweepLog[meth]))
		}
	}
	after := dbSnapshot(t, e)
	for tb := range merge(before, after) {
		b, a := before[tb], after[tb]
		if strings.Join(b, "\n") == strings.Join(a, "\n") || strings.HasPrefix(tb, "messages_fts") {
			continue // (the search index rewrites its own blocks)
		}
		t.Logf("TABLE %s changed: %d -> %d rows", tb, len(b), len(a))
		if !memberMayAdd[tb] && !strings.HasPrefix(tb, "messages_fts") {
			t.Errorf("a plain member added rows to %s", tb)
		}
		inA, inB := map[string]bool{}, map[string]bool{}
		for _, x := range a {
			inA[x] = true
		}
		for _, x := range b {
			inB[x] = true
			if !inA[x] {
				t.Errorf("a plain member changed or removed a row in %s: %.300s", tb, x)
			}
		}
		for _, x := range a {
			if !inB[x] {
				t.Logf("  + %.300s", x)
			}
		}
	}
}

// Tables where a plain member adds their own rows (messages, votes, reports, saved, events they plan,
// app state an app writes for them, the audit lines about that).
var memberMayAdd = map[string]bool{"messages": true, "reactions": true, "poll_votes": true, "saved": true, "reports": true,
	"events": true, "event_rsvps": true, "app_state": true, "audit": true, "read_marks": true}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func merge(a, b map[string][]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// sweepCall calls meth with args; when the server can't read a field's type it drops that field and
// tries again, so every handler is reached with whatever fields fit it.
var sweepLog map[string][]string

func sweepCall(c interface {
	Request(string, any) (json.RawMessage, *proto.Error)
}, meth string, args map[string]any) {
	a := map[string]any{}
	for k, v := range args {
		a[k] = v
	}
	for i := 0; i < 12; i++ {
		_, e := c.Request(meth, a)
		if e == nil || !strings.Contains(e.Msg, "cannot unmarshal") {
			if sweepLog != nil {
				code := "OK"
				if e != nil {
					code = e.Code + ": " + e.Msg
				}
				sweepLog[meth] = append(sweepLog[meth], code)
			}
			return
		}
		// "... Go struct field .allow of type uint64" or "field X.y.z of type"
		f := e.Msg[strings.Index(e.Msg, "field ")+6:]
		f = f[:strings.Index(f, " ")]
		if j := strings.LastIndex(f, "."); j >= 0 {
			f = f[j+1:]
		}
		if _, ok := a[f]; !ok {
			return
		}
		delete(a, f)
	}
}
