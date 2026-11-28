package musicbot

import (
	"os"
	"testing"
)

// The checksum file of a real yt-dlp release verifies against the pinned key; any change breaks it.
func TestYTDLPSignature(t *testing.T) {
	sums, _ := os.ReadFile("testdata/SHA2-256SUMS")
	sig, _ := os.ReadFile("testdata/SHA2-256SUMS.sig")
	if err := checkSumsSignature(sums, sig); err != nil {
		t.Fatalf("real release: %v", err)
	}
	bad := append([]byte{}, sums...)
	bad[0] ^= 1
	if checkSumsSignature(bad, sig) == nil {
		t.Fatal("changed checksums accepted")
	}
	if checkSumsSignature(sums, sig[:len(sig)-4]) == nil {
		t.Fatal("broken signature accepted")
	}
}
