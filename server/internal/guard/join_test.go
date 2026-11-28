package guard

import (
	"crypto/ed25519"
	"path/filepath"
	"testing"
	"time"

	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/proto"
	"decibel/internal/store"
)

func newGuard(t *testing.T) *Guard {
	st, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Join.RequireRules = false
	return &Guard{Cfg: cfg, Store: st}
}

func key(b byte) ed25519.PublicKey { return ed25519.NewKeyFromSeed(hubtest.Seed(b)).Public().(ed25519.PublicKey) }

var chal = make([]byte, 32)

func pow(g *Guard, k ed25519.PublicKey) proto.B64 { return hubtest.SolvePow(chal, k, g.Cfg.Join.PowBits) }

func code(e error) string {
	if pe, ok := e.(*proto.Error); ok {
		return pe.Code
	}
	if e == nil {
		return ""
	}
	return "go:" + e.Error()
}

func TestSetupCodeMakesFirstJoinerOwnerAndIsSingleUse(t *testing.T) {
	g := newGuard(t)
	sc := g.EnsureSetupCode()
	if len(sc) != 16 {
		t.Fatalf("setup code %q", sc)
	}
	if e := g.Admit(key(1), &proto.Join{SetupCode: "00000000", PowNonce: pow(g, key(1))}, chal); code(e) != "invite_required" {
		t.Fatalf("wrong setup code: %v", e)
	}
	if e := g.Admit(key(1), &proto.Join{SetupCode: sc, PowNonce: pow(g, key(1))}, chal); e != nil {
		t.Fatal(e)
	}
	if !g.Store.IsOwner(key(1)) {
		t.Fatal("not owner")
	}
	if e := g.Admit(key(2), &proto.Join{SetupCode: sc, PowNonce: pow(g, key(2))}, chal); code(e) != "invite_required" {
		t.Fatalf("setup code reused: %v", e)
	}
	if g.EnsureSetupCode() != "" {
		t.Fatal("setup code regenerated after owner exists")
	}
}

func TestReturningMemberNeedsNoJoin(t *testing.T) {
	g := newGuard(t)
	sc := g.EnsureSetupCode()
	g.Admit(key(1), &proto.Join{SetupCode: sc, PowNonce: pow(g, key(1))}, chal)
	if e := g.Admit(key(1), nil, chal); e != nil {
		t.Fatal(e)
	}
	if e := g.Admit(key(2), nil, chal); code(e) != "not_member" {
		t.Fatalf("got %v", e)
	}
}

func TestInviteOnlyRejectsWithoutInvite(t *testing.T) {
	g := newGuard(t)
	if e := g.Admit(key(2), &proto.Join{PowNonce: pow(g, key(2))}, chal); code(e) != "invite_required" {
		t.Fatalf("got %v", e)
	}
	if e := g.Admit(key(2), &proto.Join{Invite: "nope", PowNonce: pow(g, key(2))}, chal); code(e) != "bad_invite" {
		t.Fatalf("got %v", e)
	}
}

func TestInviteMaxUsesEnforced(t *testing.T) {
	g := newGuard(t)
	c, err := g.CreateInvite(key(1), 1, 0, nil)
	if err != nil || len(c) != 10 {
		t.Fatalf("invite %q %v", c, err)
	}
	if e := g.Admit(key(2), &proto.Join{Invite: c, PowNonce: pow(g, key(2))}, chal); e != nil {
		t.Fatal(e)
	}
	if e := g.Admit(key(3), &proto.Join{Invite: c, PowNonce: pow(g, key(3))}, chal); code(e) != "bad_invite" {
		t.Fatalf("second use: %v", e)
	}
}

func TestExpiredInviteRejected(t *testing.T) {
	g := newGuard(t)
	c, _ := g.CreateInvite(key(1), 0, time.Now().Add(-time.Minute).UnixMilli(), nil)
	if e := g.Admit(key(2), &proto.Join{Invite: c, PowNonce: pow(g, key(2))}, chal); code(e) != "bad_invite" {
		t.Fatalf("got %v", e)
	}
}

func TestWrongPasswordRejected(t *testing.T) {
	g := newGuard(t)
	g.Cfg.Join.InviteOnly = false
	g.Cfg.Join.PasswordHash = config.HashJoinPassword("pw")
	if e := g.Admit(key(2), &proto.Join{Password: "nah", PowNonce: pow(g, key(2))}, chal); code(e) != "bad_password" {
		t.Fatalf("got %v", e)
	}
	if e := g.Admit(key(2), &proto.Join{Password: "pw", PowNonce: pow(g, key(2))}, chal); e != nil {
		t.Fatal(e)
	}
}

func TestRulesMustBeAccepted(t *testing.T) {
	g := newGuard(t)
	g.Cfg.Join.InviteOnly = false
	g.Cfg.Join.RequireRules = true
	g.Cfg.Join.Rules = "be nice"
	if e := g.Admit(key(2), &proto.Join{PowNonce: pow(g, key(2))}, chal); code(e) != "rules" {
		t.Fatalf("got %v", e)
	}
}

// "Members must accept the rules" with no rules written: there is nothing to accept (the app shows no
// checkbox), so joining must not be blocked.
func TestNoRulesTextMeansNothingToAccept(t *testing.T) {
	g := newGuard(t)
	g.Cfg.Join.InviteOnly = false
	g.Cfg.Join.RequireRules = true
	g.Cfg.Join.Rules = "  \n"
	if e := g.Admit(key(2), &proto.Join{PowNonce: pow(g, key(2))}, chal); e != nil {
		t.Fatalf("got %v", e)
	}
}

func TestPowBelowBitsRejected(t *testing.T) {
	g := newGuard(t)
	g.Cfg.Join.InviteOnly = false
	g.Cfg.Join.PowBits = 20
	if e := g.Admit(key(2), &proto.Join{PowNonce: make([]byte, 16)}, chal); code(e) != "bad_pow" {
		t.Fatalf("got %v", e)
	}
}

func TestBannedAndRaidLock(t *testing.T) {
	g := newGuard(t)
	g.Cfg.Join.InviteOnly = false
	g.Admit(key(2), &proto.Join{PowNonce: pow(g, key(2))}, chal)
	g.Store.Ban(key(2), "spam", key(1))
	if e := g.Admit(key(2), nil, chal); code(e) != "banned" {
		t.Fatalf("banned member got %v", e)
	}
	g.Store.SetMeta("raid", "1")
	if e := g.Admit(key(3), &proto.Join{PowNonce: pow(g, key(3))}, chal); code(e) != "raid_lock" {
		t.Fatalf("raid got %v", e)
	}
}

func TestInviteGrantsRole(t *testing.T) {
	g := newGuard(t)
	rid, _ := g.Store.CreateRole("friends", "#ff8800", 1)
	c, _ := g.CreateInvite(key(1), 0, 0, &rid)
	g.Admit(key(2), &proto.Join{Invite: c, PowNonce: pow(g, key(2))}, chal)
	roles := g.Store.MemberRoles(key(2))
	if len(roles) != 1 || roles[0] != rid {
		t.Fatalf("roles %v", roles)
	}
}
