package app

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"decibel/internal/hub/hubtest"
	"decibel/internal/perm"
	"decibel/internal/proto"
)

// helper: a member with exactly the given server permission bits via a role at position 5.
func (e *env) memberWith(seed byte, perms uint64) *hubtest.Client {
	var r struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustT(e.t)(e.owner.Request("role.create", map[string]any{"name": "staff", "position": 5, "perms": u64(perms)})), &r)
	c := e.join(seed)
	mustT(e.t)(e.owner.Request("role.assign", map[string]any{"token": tok(c), "role_id": r.Role.ID, "on": true}))
	return c
}

func TestInviteCannotGrantHigherOrUnheldRole(t *testing.T) {
	e := newEnv(t)
	var admin struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("role.create", map[string]any{"name": "admin", "position": 9, "perms": u64(perm.ADMIN)})), &admin)
	m := e.memberWith(2, perm.MANAGE_SERVER)
	_, er := m.Request("invite.create", map[string]any{"role_id": admin.Role.ID})
	wantErr(t, er, "forbidden")
	_, er = m.Request("invite.create", map[string]any{"role_id": 0})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("invite.create", map[string]any{"role_id": admin.Role.ID}))
}

func TestConfigSetNetworkKeysOwnerOnly(t *testing.T) {
	e := newEnv(t)
	m := e.memberWith(2, perm.MANAGE_SERVER)
	_, er := m.Request("server.config.set", map[string]any{"patch": map[string]any{"server": map[string]any{"listen": "0.0.0.0:1"}}})
	wantErr(t, er, "forbidden")
	_, er = m.Request("server.config.set", map[string]any{"patch": map[string]any{"tls": map[string]any{"cert_file": "/x"}}})
	wantErr(t, er, "forbidden")
	mustT(t)(m.Request("server.config.set", map[string]any{"patch": map[string]any{"server": map[string]any{"name": "ok"}}}))
	_, er = e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"join": map[string]any{"pow_bits": 25}}})
	wantErr(t, er, "invalid")
}

func TestConfigSetDuringTrafficIsRaceFree(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"limits": map[string]any{"max_message_chars": 4000 + i}}})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			b.Request("msg.send", map[string]any{"channel_id": ch, "body": "x"})
		}
	}()
	wg.Wait()
}

func TestRequestsAreRateLimitedPerSession(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	var last *proto.Error
	for i := 0; i < 60; i++ {
		if _, er := b.Request("msg.history", map[string]any{"channel_id": e.firstChannel()}); er != nil {
			last = er
			break
		}
	}
	if last == nil || last.Code != "rate_limited" {
		t.Fatalf("60 rapid requests not limited: %v", last)
	}
}

func TestReactionsPerMessageCapped(t *testing.T) {
	e := newEnv(t)
	var m msg
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "hi"})), &struct{ Message *msg }{&m})
	var er *proto.Error
	for i := 0; i < 25 && er == nil; i++ {
		_, er = e.owner.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": strings.Repeat("a", 1) + string(rune('A'+i))})
	}
	wantErr(t, er, "too_many_reactions")
}

func TestTimedOutCannotReactOrEdit(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	var m msg
	json.Unmarshal(mustT(t)(b.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "hi"})), &struct{ Message *msg }{&m})
	mustT(t)(e.owner.Request("mod.timeout", map[string]any{"token": tok(b), "seconds": 60}))
	_, er := b.Request("react.toggle", map[string]any{"message_id": m.ID, "emoji": "x"})
	wantErr(t, er, "timed_out")
	_, er = b.Request("msg.edit", map[string]any{"id": m.ID, "body": "y"})
	wantErr(t, er, "timed_out")
}

func TestSameBytesByTwoUploadersBothUsable(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	data := "\x89PNG\r\n\x1a\nshared"
	f, _ := e.app.Files.Put(e.owner.Pub(), strings.NewReader(data), 1<<20)
	if _, err := e.app.Files.Put(b.Pub(), strings.NewReader(data), 1<<20); err != nil {
		t.Fatal(err)
	}
	mustT(t)(b.Request("profile.set", signedProfile(b, e.app.FP, 5, `"avatar":"`+f.Hash+`",`)))
}
