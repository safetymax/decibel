package app

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"decibel/internal/ident"
	"decibel/internal/perm"
)

// Onboarding: only managers set it up, only harmless roles, picks give roles and changing picks
// takes back only what onboarding gave.
func TestOnboarding(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mk := func(name string, p uint64) int64 {
		var r struct{ Role struct{ ID int64 } }
		json.Unmarshal(mustT(t)(e.owner.Request("role.create", map[string]any{"name": name, "position": 2, "perms": u64(p)})), &r)
		return r.Role.ID
	}
	mc, valheim, mod := mk("minecraft", perm.VIEW), mk("valheim", perm.VIEW), mk("mod", perm.KICK)
	id := func(n int64) string { return strconv.FormatInt(n, 10) }
	cfg := func(roleA, roleB int64) map[string]any {
		return map[string]any{"enabled": true, "welcome": "Hi!", "questions": []map[string]any{
			{"id": "q1", "title": "Which games?", "multi": true, "options": []map[string]any{
				{"id": "a", "label": "Minecraft", "role_id": id(roleA)}, {"id": "b", "label": "Valheim", "role_id": id(roleB)}}},
			{"id": "q2", "title": "Pings?", "options": []map[string]any{{"id": "y", "label": "Yes", "role_id": "0"}, {"id": "n", "label": "No", "role_id": "0"}}},
		}}
	}
	_, er := b.Request("onboarding.set", cfg(mc, valheim))
	wantErr(t, er, "forbidden")
	_, er = e.owner.Request("onboarding.set", cfg(mc, mod))
	wantErr(t, er, "bad_request")
	mustT(t)(e.owner.Request("onboarding.set", cfg(mc, valheim)))

	var g struct {
		Answered bool
		Onboarding onboarding
	}
	json.Unmarshal(mustT(t)(b.Request("onboarding.get", nil)), &g)
	if g.Answered || len(g.Onboarding.Questions) != 2 {
		t.Fatalf("get %+v", g)
	}
	_, er = b.Request("onboarding.answer", map[string]any{"picks": []string{"y", "n"}})
	wantErr(t, er, "bad_request") // one answer only on a single-choice question
	mustT(t)(b.Request("onboarding.answer", map[string]any{"picks": []string{"a", "b", "y"}}))
	key := b.Pub()
	if r := e.app.Store.MemberRoles(key); !slices.Contains(r, mc) || !slices.Contains(r, valheim) {
		t.Fatalf("roles after picks %v", r)
	}
	// a moderator also gave valheim by hand? onboarding still only removes what it gave: drop 'b'
	mustT(t)(b.Request("onboarding.answer", map[string]any{"picks": []string{"a"}}))
	if r := e.app.Store.MemberRoles(key); !slices.Contains(r, mc) || slices.Contains(r, valheim) {
		t.Fatalf("roles after changing picks %v", r)
	}
	// a role given by hand (not from onboarding picks) stays when skipping
	mustT(t)(e.owner.Request("role.assign", map[string]any{"token": ident.AccountToken(key), "role_id": valheim, "on": true}))
	mustT(t)(b.Request("onboarding.answer", map[string]any{"picks": []string{}}))
	if r := e.app.Store.MemberRoles(key); slices.Contains(r, mc) || !slices.Contains(r, valheim) {
		t.Fatalf("roles after skipping %v", r)
	}
	json.Unmarshal(mustT(t)(b.Request("onboarding.get", nil)), &g)
	if !g.Answered {
		t.Fatal("skipping should count as answered")
	}
}
