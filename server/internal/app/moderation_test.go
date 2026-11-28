package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"decibel/internal/hub"
	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/proto"
)

func tok(c *hubtest.Client) string { return ident.AccountToken(c.Pub()) }

func TestKickDisconnectsAndRequiresInvite(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mustT(t)(e.owner.Request("mod.kick", map[string]any{"token": tok(b), "reason": "bye"}))
	select {
	case code := <-b.Closed:
		if code != hub.CloseKicked {
			t.Fatalf("close code %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not disconnected")
	}
	if _, er := hubtest.Dial(t, e.srv.URL, hubtest.Seed(2), nil); er == nil || er.Code != "not_member" {
		t.Fatalf("rejoin without invite: %v", er)
	}
}

func TestBanRejectsReconnect(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mustT(t)(e.owner.Request("mod.ban", map[string]any{"token": tok(b), "reason": "spam"}))
	r, _ := e.owner.Request("invite.create", map[string]any{})
	var inv struct{ Code string }
	json.Unmarshal(r, &inv)
	if _, er := hubtest.Dial(t, e.srv.URL, hubtest.Seed(2), &proto.Join{Invite: inv.Code}); er == nil || er.Code != "banned" {
		t.Fatalf("banned rejoin: %v", er)
	}
	mustT(t)(e.owner.Request("mod.unban", map[string]any{"token": tok(b)}))
	if _, er := hubtest.Dial(t, e.srv.URL, hubtest.Seed(2), &proto.Join{Invite: inv.Code}); er != nil {
		t.Fatalf("after unban: %v", er)
	}
}

func TestTimeoutBlocksSend(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mustT(t)(e.owner.Request("mod.timeout", map[string]any{"token": tok(b), "seconds": 60}))
	_, er := b.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "x"})
	wantErr(t, er, "timed_out")
	mustT(t)(e.owner.Request("mod.timeout", map[string]any{"token": tok(b), "seconds": 0}))
	mustT(t)(b.Request("msg.send", map[string]any{"channel_id": e.firstChannel(), "body": "x"}))
}

func TestCannotModerateHigherRole(t *testing.T) {
	e := newEnv(t)
	var r struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("role.create", map[string]any{"name": "mod", "position": 5, "perms": "224"})), &r) // KICK|BAN|TIMEOUT
	var r2 struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("role.create", map[string]any{"name": "senior", "position": 9})), &r2)
	m := e.join(2)
	s := e.join(3)
	mustT(t)(e.owner.Request("role.assign", map[string]any{"token": tok(m), "role_id": r.Role.ID, "on": true}))
	mustT(t)(e.owner.Request("role.assign", map[string]any{"token": tok(s), "role_id": r2.Role.ID, "on": true}))
	_, er := m.Request("mod.kick", map[string]any{"token": tok(s)})
	wantErr(t, er, "forbidden")
	_, er = m.Request("mod.ban", map[string]any{"token": tok(e.owner)})
	wantErr(t, er, "forbidden")
	n := e.join(4)
	mustT(t)(m.Request("mod.timeout", map[string]any{"token": tok(n), "seconds": 5}))
}

func TestRaidOnRejectsJoins(t *testing.T) {
	e := newEnv(t)
	mustT(t)(e.owner.Request("server.raid", map[string]any{"on": true}))
	r, _ := e.owner.Request("invite.create", map[string]any{})
	var inv struct{ Code string }
	json.Unmarshal(r, &inv)
	if _, er := hubtest.Dial(t, e.srv.URL, hubtest.Seed(5), &proto.Join{Invite: inv.Code}); er == nil || er.Code != "raid_lock" {
		t.Fatalf("got %v", er)
	}
}

func TestEveryActionAudited(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	c := e.join(3)
	mustT(t)(e.owner.Request("mod.timeout", map[string]any{"token": tok(b), "seconds": 5}))
	mustT(t)(e.owner.Request("mod.kick", map[string]any{"token": tok(b)}))
	mustT(t)(e.owner.Request("mod.ban", map[string]any{"token": tok(c)}))
	mustT(t)(e.owner.Request("server.raid", map[string]any{"on": false}))
	mustT(t)(e.owner.Request("mod.purge", map[string]any{"channel_id": e.firstChannel(), "count": 5}))
	var a struct{ Entries []struct{ Action string } }
	json.Unmarshal(mustT(t)(e.owner.Request("audit.list", map[string]any{})), &a)
	got := []string{}
	for _, x := range a.Entries {
		got = append(got, x.Action)
	}
	s := strings.Join(got, ",")
	for _, want := range []string{"timeout", "kick", "ban", "raid", "purge", "invite.create"} {
		if !strings.Contains(s, want) {
			t.Errorf("audit missing %s: %s", want, s)
		}
	}
	d := e.join(4)
	_, er := d.Request("audit.list", map[string]any{})
	if er == nil {
		t.Fatal("non-admin read audit")
	}
}

func TestInviteCreateLink(t *testing.T) {
	e := newEnv(t)
	e.app.C().Server.PublicHost = "box.example.ts.net"
	var inv struct{ Code, Link string }
	json.Unmarshal(mustT(t)(e.owner.Request("invite.create", map[string]any{})), &inv)
	want := "decibel://box.example.ts.net:7700/?fp=" + e.app.FP + "&i=" + inv.Code
	if inv.Link != want {
		t.Fatalf("link %s want %s", inv.Link, want)
	}
	b := e.join(2)
	_, er := b.Request("invite.create", map[string]any{})
	wantErr(t, er, "forbidden")
}

func TestConfigSetRejectsNonAdmin(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	_, er := b.Request("server.config.set", map[string]any{"patch": map[string]any{"server": map[string]any{"name": "pwned"}}})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"server": map[string]any{"name": "Max's"}, "join": map[string]any{"pow_bits": 20}}}))
	_, er = e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"join": map[string]any{"pow_bits": 40}}})
	wantErr(t, er, "invalid")
	if e.app.C().Server.Name != "Max's" {
		t.Fatal("config not applied")
	}
}

func TestAdminCanGrantOwnRoleButNotRevokeIt(t *testing.T) {
	e := newEnv(t)
	var r struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("role.create", map[string]any{"name": "Admin", "position": 5, "perms": "9223372036854775808"})), &r) // ADMIN
	var plain struct{ Role struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("role.create", map[string]any{"name": "Helper", "position": 5})), &plain)
	a := e.join(2)
	b := e.join(3)
	mustT(t)(e.owner.Request("role.assign", map[string]any{"token": tok(a), "role_id": r.Role.ID, "on": true}))
	mustT(t)(a.Request("role.assign", map[string]any{"token": tok(b), "role_id": r.Role.ID, "on": true}))
	_, er := a.Request("role.assign", map[string]any{"token": tok(b), "role_id": r.Role.ID, "on": false})
	wantErr(t, er, "forbidden")
	// A non-admin role at the same level: granting is fine too, since the actor is admin at that level.
	mustT(t)(a.Request("role.assign", map[string]any{"token": tok(b), "role_id": plain.Role.ID, "on": true}))
	mustT(t)(e.owner.Request("role.assign", map[string]any{"token": tok(b), "role_id": r.Role.ID, "on": false}))
}
