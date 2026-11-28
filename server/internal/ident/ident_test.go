package ident

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type vecFile struct {
	Keys []struct {
		Seed, Pub, Fingerprint, Formatted, Token string
	}
}

func loadVecs(t *testing.T) vecFile {
	b, err := os.ReadFile("../../../shared/vectors/ident.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vecFile
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVectors(t *testing.T) {
	for _, k := range loadVecs(t).Keys {
		seed, _ := hex.DecodeString(k.Seed)
		pub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
		if hex.EncodeToString(pub) != k.Pub {
			t.Fatalf("pub mismatch")
		}
		if got := Fingerprint(pub); got != k.Fingerprint {
			t.Errorf("fingerprint %s want %s", got, k.Fingerprint)
		}
		if got := FormatFingerprint(k.Fingerprint); got != k.Formatted {
			t.Errorf("formatted %s want %s", got, k.Formatted)
		}
		if got := AccountToken(pub); got != k.Token {
			t.Errorf("token %s want %s", got, k.Token)
		}
		back, err := ParseAccountToken(k.Token)
		if err != nil || !back.Equal(pub) {
			t.Errorf("parse token: %v", err)
		}
	}
}

func TestParseAccountTokenRejects(t *testing.T) {
	tok := loadVecs(t).Keys[0].Token
	for _, bad := range []string{"xx1-" + tok[4:], tok[:len(tok)-2], "db1-", tok + "aa"} {
		if _, err := ParseAccountToken(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestLoadOrCreateServerKey(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.key")
	k1, err := LoadOrCreateServerKey(p)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := LoadOrCreateServerKey(p)
	if err != nil || !k1.Equal(k2) {
		t.Fatalf("reload differs: %v", err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}
