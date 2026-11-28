package directory

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"

	"decibel/internal/ident"
)

func TestSignVerify(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	fp := ident.Fingerprint(priv.Public().(ed25519.PublicKey))
	l := Sign(priv, Listing{Name: "Friday <Club> & friends", About: "games", Tags: []string{"games", "de"}, Lang: "de", Members: 40, Link: "decibel://h:7700/?fp=" + fp + "&i=abc", At: 1})
	if err := Verify(l); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(Canonical(l)), `"name":"Friday <Club> & friends"`) {
		t.Fatalf("canonical escapes html: %s", Canonical(l))
	}
	bad := l
	bad.Members = 400
	if Verify(bad) == nil {
		t.Fatal("changed listing verified")
	}
	// another server's key with this server's fingerprint/link
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	o := Sign(other, Listing{Name: "x", Link: "decibel://h:7700/?fp=" + fp + "&i=abc"})
	if Verify(o) == nil {
		t.Fatal("link to another fingerprint verified")
	}
}

func TestRound(t *testing.T) {
	m, o := Round(42, 7)
	if m != 40 || o != 5 {
		t.Fatal(m, o)
	}
	m, o = Round(3, 2)
	if m != 3 || o != 2 {
		t.Fatal(m, o)
	}
}
