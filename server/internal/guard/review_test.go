package guard

import (
	"testing"

	"decibel/internal/config"
	"decibel/internal/proto"
)

func TestPowCheckedBeforePasswordAndInvite(t *testing.T) {
	g := newGuard(t)
	g.Cfg.Join.PowBits = 12
	g.Cfg.Join.PasswordHash = config.HashJoinPassword("pw")
	// No PoW: must fail on PoW before any password (argon2) work, so it is no password oracle.
	if e := g.Admit(key(2), &proto.Join{Invite: "whatever", Password: "guess"}, chal); code(e) != "bad_pow" {
		t.Fatalf("got %v", e)
	}
	// Valid PoW but bogus invite: invite is rejected before the password is checked.
	if e := g.Admit(key(2), &proto.Join{Invite: "nope", Password: "guess", PowNonce: pow(g, key(2))}, chal); code(e) != "bad_invite" {
		t.Fatalf("got %v", e)
	}
}

func TestSetupCodeNeedsPowAndIsLong(t *testing.T) {
	g := newGuard(t)
	sc := g.EnsureSetupCode()
	if len(sc) < 12 {
		t.Fatalf("setup code too short: %q", sc)
	}
	if e := g.Admit(key(1), &proto.Join{SetupCode: sc}, chal); code(e) != "bad_pow" {
		t.Fatalf("setup without pow: %v", e)
	}
	if e := g.Admit(key(1), &proto.Join{SetupCode: sc, PowNonce: pow(g, key(1))}, chal); e != nil {
		t.Fatal(e)
	}
}
