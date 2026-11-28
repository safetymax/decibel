// Package guard decides who may join and act: invites, join password,
// proof-of-work, rate limits, bans and moderation actions.
package guard

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"strings"

	"decibel/internal/config"
	"decibel/internal/proto"
	"decibel/internal/store"
)

type Guard struct {
	// SharedBan: a followed server's shared ban list names this newcomer; a non-empty answer blocks
	// the join with that text (lists set to "tell moderators" answer "" and notify on their own).
	SharedBan func(pub ed25519.PublicKey) string
	Cfg   *config.Config         // static config (tests)
	Conf  func() *config.Config  // live config snapshot (app); wins over Cfg
	Store *store.Store
}

func (g *Guard) c() *config.Config {
	if g.Conf != nil {
		return g.Conf()
	}
	return g.Cfg
}

// argonSlots caps concurrent password checks (64 MiB each).
var argonSlots = make(chan struct{}, 2)

// Admit lets a returning member in, or runs the join checks for a newcomer:
// ban -> PoW -> setup code -> raid lock -> invite (checked, not consumed) -> rules -> password -> consume invite.
// PoW comes first so that no expensive or secret-dependent work happens for free.
func (g *Guard) Admit(pub ed25519.PublicKey, join *proto.Join, powChallenge []byte) error {
	if g.Store.IsBanned(pub) {
		return proto.Err("banned", "you are banned from this server")
	}
	if g.Store.IsMember(pub) {
		return nil
	}
	if join == nil {
		return proto.Err("not_member", "you are not a member of this server")
	}
	if g.SharedBan != nil {
		if why := g.SharedBan(pub); why != "" {
			return proto.Err("shared_ban", why)
		}
	}
	cfg := g.c()
	if !proto.PowValid(powChallenge, pub, join.PowNonce, cfg.Join.PowBits) {
		return proto.Err("bad_pow", "proof-of-work missing or too weak")
	}
	if sc := g.Store.Meta("setup_code"); sc != "" && join.SetupCode != "" &&
		subtle.ConstantTimeCompare([]byte(sc), []byte(join.SetupCode)) == 1 && !g.Store.HasOwner() {
		if err := g.Store.AddMember(pub, true); err != nil {
			return err
		}
		return g.Store.SetMeta("setup_code", "")
	}
	if g.Store.Meta("raid") == "1" {
		return proto.Err("raid_lock", "this server is not accepting new members right now")
	}
	needInvite := cfg.Join.InviteOnly || join.Invite != ""
	if needInvite {
		if join.Invite == "" {
			return proto.Err("invite_required", "this server is invite-only")
		}
		if !g.Store.InviteUsable(join.Invite) {
			return proto.Err("bad_invite", "this invite is invalid, used up, or expired")
		}
	}
	if cfg.Join.RequireRules && strings.TrimSpace(cfg.Join.Rules) != "" && !join.AcceptRules {
		return proto.Err("rules", "you must accept the server rules")
	}
	argonSlots <- struct{}{}
	ok := cfg.CheckJoinPassword(join.Password)
	<-argonSlots
	if !ok {
		return proto.Err("bad_password", "wrong server password")
	}
	var inv *store.Invite
	if needInvite {
		var err error
		if inv, err = g.Store.UseInvite(join.Invite); err != nil {
			return err
		}
		if inv == nil {
			return proto.Err("bad_invite", "this invite is invalid, used up, or expired")
		}
	}
	if err := g.Store.AddMember(pub, false); err != nil {
		return err
	}
	if inv != nil && inv.RoleID != nil {
		return g.Store.AssignRole(pub, *inv.RoleID, true)
	}
	return nil
}

// EnsureSetupCode returns the one-time owner setup code, creating it while no owner exists.
func (g *Guard) EnsureSetupCode() string {
	if g.Store.HasOwner() {
		g.Store.SetMeta("setup_code", "")
		return ""
	}
	if sc := g.Store.Meta("setup_code"); len(sc) >= 12 {
		return sc
	}
	b := make([]byte, 10)
	rand.Read(b)
	sc := strings.ToLower(b32.EncodeToString(b))[:16] // 80 bits
	g.Store.SetMeta("setup_code", sc)
	return sc
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// CreateInvite makes a 10-char lowercase base32 code. maxUses 0 = unlimited, expiresAt 0 = never (ms).
func (g *Guard) CreateInvite(by ed25519.PublicKey, maxUses int, expiresAt int64, roleID *int64) (string, error) {
	b := make([]byte, 7)
	rand.Read(b)
	code := strings.ToLower(b32.EncodeToString(b))[:10]
	return code, g.Store.CreateInvite(code, by, maxUses, expiresAt, roleID)
}
