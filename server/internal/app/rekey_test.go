package app

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/perm"
)

func TestMemberRekeyMovesEverything(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "from my persona"}))
	r := mustT(t)(e.owner.Request("role.create", map[string]any{"name": "friends", "position": 2, "perms": u64(perm.VIEW)}))
	var role struct{ Role struct{ ID int64 } }
	json.Unmarshal(r, &role)
	mustT(t)(e.owner.Request("role.assign", map[string]any{"token": tok(b), "role_id": role.Role.ID, "on": true}))

	main := ed25519.NewKeyFromSeed(hubtest.Seed(9))
	mainTok := ident.AccountToken(main.Public().(ed25519.PublicKey))
	bad := ed25519.Sign(main, []byte(RekeyContext+"someone-else"))
	_, er := b.Request("member.rekey", map[string]any{"token": mainTok, "sig": base64.RawURLEncoding.EncodeToString(bad)})
	wantErr(t, er, "bad_signature")
	sig := ed25519.Sign(main, []byte(RekeyContext+tok(b)))
	mustT(t)(b.Request("member.rekey", map[string]any{"token": mainTok, "sig": base64.RawURLEncoding.EncodeToString(sig)}))

	// The main identity connects without an invite and owns the role and the message.
	c, er := hubtest.Dial(t, e.srv.URL, hubtest.Seed(9), nil)
	if er != nil {
		t.Fatalf("main identity can't connect: %v", er)
	}
	m, _ := e.app.Store.Member(main.Public().(ed25519.PublicKey))
	if m == nil || len(m.Roles) == 0 {
		t.Fatalf("role not moved: %+v", m)
	}
	h := mustT(t)(c.Request("msg.history", map[string]any{"channel_id": ch}))
	if !strings.Contains(string(h), mainTok) {
		t.Fatal("message not moved to the new identity")
	}
	// The persona is no longer a member.
	if e.app.Store.IsMember(ed25519.NewKeyFromSeed(hubtest.Seed(2)).Public().(ed25519.PublicKey)) {
		t.Fatal("old key still a member")
	}
	// Moving onto an existing member is refused.
	d := e.join(3)
	sig2 := ed25519.Sign(main, []byte(RekeyContext+tok(d)))
	_, er = d.Request("member.rekey", map[string]any{"token": mainTok, "sig": base64.RawURLEncoding.EncodeToString(sig2)})
	wantErr(t, er, "exists")
}
