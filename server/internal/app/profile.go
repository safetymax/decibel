package app

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/profile"
	"decibel/internal/proto"
	"decibel/internal/store"
)

func (a *App) registerProfile() {
	a.Hub.Register("profile.set", a.profileSet)
	a.Hub.Register("member.rekey", a.memberRekey)
}

func (a *App) profileSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Doc string    `json:"doc"`
		Sig proto.B64 `json:"sig"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	p, err := profile.Verify([]byte(req.Doc), req.Sig, s.Key(), a.FP)
	if err != nil {
		return nil, err
	}
	m, _ := a.Store.Member(s.Key())
	if m == nil {
		return nil, proto.Err("not_member", "not a member")
	}
	if p.UpdatedAt <= m.ProfileUpdated {
		return nil, proto.Err("stale", "a newer profile is already stored")
	}
	if p.UpdatedAt > time.Now().Add(5*time.Minute).UnixMilli() {
		return nil, proto.Err("bad_profile", "updated_at is in the future")
	}
	limits := map[string]int{p.Avatar: a.C().Profiles.AvatarMaxKB, p.Banner: a.C().Profiles.BannerMaxKB}
	var effectBytes int64
	for _, h := range p.Assets() {
		f := a.Store.File(h)
		if f == nil || !a.Store.IsUploader(h, s.Key()) {
			return nil, proto.Err("bad_asset", "profile images must be uploaded by you to this server")
		}
		if max, ok := limits[h]; ok && h != "" {
			if f.Size > int64(max)*1024 {
				return nil, proto.Err("bad_asset", fmt.Sprintf("image is larger than %d KB", max))
			}
			continue
		}
		effectBytes += f.Size
	}
	if effectBytes > int64(a.C().Profiles.EffectAssetsMaxKB)*1024 {
		return nil, proto.Err("bad_asset", fmt.Sprintf("effect images exceed %d KB", a.C().Profiles.EffectAssetsMaxKB))
	}
	if err := a.Store.SetProfile(s.Key(), req.Doc, req.Sig, p.UpdatedAt); err != nil {
		return nil, err
	}
	a.Hub.BroadcastAll("profile.update", map[string]any{"token": ident.AccountToken(s.Key()), "profile": req.Doc, "sig": req.Sig})
	return nil, nil
}

// RekeyContext is what the new (main) key signs to take over a persona membership.
const RekeyContext = "decibel-rekey-v1:"

// memberRekey moves the caller's membership to their main identity (personas were removed).
// The new key proves itself by signing RekeyContext + the old account token.
func (a *App) memberRekey(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token string    `json:"token"`
		Sig   proto.B64 `json:"sig"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	nw, err := tokenKey(req.Token)
	if err != nil {
		return nil, err
	}
	old := s.Key()
	oldTok := ident.AccountToken(old)
	if !ed25519.Verify(nw, []byte(RekeyContext+oldTok), req.Sig) {
		return nil, proto.Err("bad_signature", "the new identity's signature doesn't match")
	}
	if a.Store.IsBanned(nw) {
		return nil, proto.Err("banned", "that identity is banned here")
	}
	if err := a.Store.Rekey(old, nw); err != nil {
		if errors.Is(err, store.ErrExists) {
			return nil, proto.Err("exists", "that identity is already a member here")
		}
		return nil, err
	}
	a.voiceKick(old, "left")
	a.Store.Audit(nw, "member.rekey", oldTok, "")
	a.Hub.BroadcastAll("members.update", map[string]any{"removed": oldTok, "reason": "rekey"})
	a.pushStructure()
	return map[string]any{"token": req.Token}, nil
}
