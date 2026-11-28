package directory

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"testing"

	"decibel/internal/ident"
)

// TestWriteClientVector writes a signed listing for the client's tests (client/src/lib/directory.test.ts)
// when DECIBEL_WRITE_VECTOR=<path> is set; otherwise it only checks the fixed key signs reproducibly.
func TestWriteClientVector(t *testing.T) {
	priv := ed25519.NewKeyFromSeed(make([]byte, 32))
	fp := ident.Fingerprint(priv.Public().(ed25519.PublicKey))
	l := Sign(priv, Listing{Name: "Friday \"Club\" <&> Ü", About: "Games, voice\nand more", Tags: []string{"games", "de"}, Lang: "de", Members: 40, Online: 5,
		Link: "decibel://friday.example:7700/?fp=" + fp + "&i=pub1", At: 1795780000000})
	if err := Verify(l); err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("DECIBEL_WRITE_VECTOR"); p != "" {
		b, _ := json.MarshalIndent(l, "", "  ")
		os.WriteFile(p, b, 0o644)
	}
}
