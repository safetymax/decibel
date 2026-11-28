package ident

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// Writes shared/vectors/selfsigned-cert.json when DECIBEL_GEN_VECTORS=1 (a Go-made certificate for
// the first ident vector key), so the Rust side can check it reads our certificates the same way.
func TestGenSelfSignedVector(t *testing.T) {
	if os.Getenv("DECIBEL_GEN_VECTORS") != "1" {
		t.Skip("set DECIBEL_GEN_VECTORS=1 to regenerate")
	}
	seed, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	key := ed25519.NewKeyFromSeed(seed)
	c, err := SelfSignedCert(key, []string{"203.0.113.5"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(map[string]string{"der_hex": hex.EncodeToString(c.Certificate[0]), "fingerprint": Fingerprint(key.Public().(ed25519.PublicKey))}, "", "  ")
	if err := os.WriteFile("../../../shared/vectors/selfsigned-cert.json", append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
