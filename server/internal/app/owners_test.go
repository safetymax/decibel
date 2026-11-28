package app

import (
	"crypto/ed25519"
	"testing"

	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
)

func TestCoOwnersAndNotices(t *testing.T) {
	h := newEnv(t)
	bob := h.join(2)
	bobTok := ident.AccountToken(ed25519.NewKeyFromSeed(hubtest.Seed(2)).Public().(ed25519.PublicKey))
	// Bob can't make himself owner
	if _, e := bob.Request("owner.set", map[string]any{"token": bobTok, "owner": true}); e == nil {
		t.Fatal("member made himself owner")
	}
	// the owner can't step down while alone
	ownerTok := ident.AccountToken(ed25519.NewKeyFromSeed(hubtest.Seed(1)).Public().(ed25519.PublicKey))
	if _, e := h.owner.Request("owner.set", map[string]any{"token": ownerTok, "owner": false}); e == nil || e.Code != "last_owner" {
		t.Fatalf("last owner stepped down: %v", e)
	}
	if _, e := h.owner.Request("owner.set", map[string]any{"token": bobTok, "owner": true}); e != nil {
		t.Fatal(e)
	}
	// notices reach owners (Bob now too), not members
	h.app.SetOwnerNotice("disk", "warn", "Disk almost full", "storage")
	if _, ok := bob.Next("owner.notices", 2e9); !ok {
		t.Fatal("co-owner got no notice")
	}
	ns := h.app.OwnerNotices()
	if len(ns) != 1 || ns[0].Where != "storage" {
		t.Fatalf("notices %+v", ns)
	}
	h.app.SetOwnerNotice("disk", "", "", "")
	if len(h.app.OwnerNotices()) != 0 {
		t.Fatal("notice not cleared")
	}
	// now the first owner may step down: Bob stays owner
	if _, e := h.owner.Request("owner.set", map[string]any{"token": ownerTok, "owner": false}); e != nil {
		t.Fatal(e)
	}
}
