package helperbot

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decibel/internal/app"
	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/store"
)

func waitFor(t *testing.T, c *hubtest.Client, typ, text string, d time.Duration) json.RawMessage {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		m, ok := c.Next(typ, time.Until(deadline))
		if !ok {
			break
		}
		if strings.Contains(string(m), text) {
			return m
		}
		if strings.Contains(text, "read the rules") {
			t.Logf("seen: %.200s", m)
		}
	}
	select {
	case code := <-c.Closed:
		t.Fatalf("no %s with %q: connection closed (%v)", typ, text, code)
	default:
	}
	t.Fatalf("no %s with %q", typ, text)
	return nil
}

func TestHelperBot(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Join.RequireRules = false
	cfg.Server.DataDir = dir
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	defer st.Close()
	a, err := app.New(cfg, "", st, ed25519.NewKeyFromSeed(hubtest.Seed(200)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	owner, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{SetupCode: a.Guard.EnsureSetupCode()})
	if e != nil {
		t.Fatal(e)
	}
	var w struct{ Channels []struct{ ID int64; Kind string } }
	json.Unmarshal(owner.Welcome, &w)
	var text int64
	for _, c := range w.Channels {
		if c.Kind == "text" && text == 0 {
			text = c.ID
		}
	}
	m := New(a)
	a.PatchConfig(nil, true, map[string]any{"helperbot": map[string]any{"enabled": true}}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	go m.Run(ctx)
	for m.Bot() == nil || !strings.HasPrefix(m.Bot().Status(), "online") {
		if ctx.Err() != nil {
			t.Fatal("helper never came online")
		}
		time.Sleep(50 * time.Millisecond)
	}
	botTok := m.Bot().c.Token()
	say := func(body string) {
		t.Helper()
		if _, er := owner.Request("msg.send", map[string]any{"channel_id": text, "body": body}); er != nil {
			t.Fatal(er)
		}
	}
	// reminders
	say("!remind 2s stretch your legs")
	waitFor(t, owner, "msg.new", "remind you in a minute", 5*time.Second)
	waitFor(t, owner, "msg.new", "reminder: stretch your legs", 12*time.Second)
	say("!remind whenever")
	waitFor(t, owner, "msg.new", "When, and what?", 5*time.Second)

	// role buttons: the host gives the helper a role that may manage roles, above the game role
	var r struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustReq(t, owner, "role.create", map[string]any{"name": "Helpers", "position": 5, "perms": fmt.Sprint(perm.MANAGE_ROLES | perm.VIEW | perm.SEND)}), &r)
	mustReq(t, owner, "role.assign", map[string]any{"token": botTok, "role_id": r.Role.ID, "on": true})
	var g struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustReq(t, owner, "role.create", map[string]any{"name": "Minecraft", "position": 2}), &g)
	time.Sleep(300 * time.Millisecond)
	say("!roles minecraft")
	card := waitFor(t, owner, "msg.new", "Pick your roles", 5*time.Second)
	var cm struct{ Message struct{ ID int64 } }
	json.Unmarshal(card, &cm)
	b, e := hubtest.Dial(t, srv.URL, hubtest.Seed(3), &proto.Join{Invite: mustInvite(t, owner)})
	if e != nil {
		t.Fatal(e)
	}
	mustReq(t, b, "msg.press", map[string]any{"message_id": cm.Message.ID, "button": fmt.Sprintf("role:%d", g.Role.ID)})
	waitFor(t, owner, "msg.new", "has Minecraft now", 5*time.Second)
	mb, _ := st.Member(b.Pub())
	if mb == nil || !contains(mb.Roles, g.Role.ID) {
		t.Fatalf("role not given: %+v", mb)
	}
	// a member without Manage roles can't make role buttons
	if _, er := b.Request("msg.send", map[string]any{"channel_id": text, "body": "!roles minecraft"}); er != nil {
		t.Fatal(er)
	}
	waitFor(t, owner, "msg.new", "Only people who can manage roles", 5*time.Second)

	// welcome
	say(fmt.Sprintf("!welcome <#%d> Hi {name}, read the rules!", text))
	waitFor(t, owner, "msg.new", "New members will be greeted", 5*time.Second)
	c, e := hubtest.Dial(t, srv.URL, hubtest.Seed(4), &proto.Join{Invite: mustInvite(t, owner)})
	if e != nil {
		t.Fatal(e)
	}
	waitFor(t, owner, "msg.new", ident.AccountToken(c.Pub())+`\u003e, read the rules!`, 25*time.Second)
}

func contains(xs []int64, x int64) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func mustReq(t *testing.T, c *hubtest.Client, typ string, d any) json.RawMessage {
	t.Helper()
	r, er := c.Request(typ, d)
	if er != nil {
		t.Fatalf("%s: %v", typ, er)
	}
	return r
}

func mustInvite(t *testing.T, c *hubtest.Client) string {
	var inv struct{ Code string }
	json.Unmarshal(mustReq(t, c, "invite.create", map[string]any{"max_uses": 1}), &inv)
	return inv.Code
}
