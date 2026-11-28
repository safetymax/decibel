// Package ident holds the server's long-term key and the text encodings of
// keys that users see: server fingerprints and account tokens.
package ident

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// LoadOrCreateServerKey reads the 32-byte seed at path, or creates one (mode 0600).
func LoadOrCreateServerKey(path string) (ed25519.PrivateKey, error) {
	b, err := os.ReadFile(path)
	if err == nil {
		if len(b) != ed25519.SeedSize {
			return nil, fmt.Errorf("server key %s: bad length %d", path, len(b))
		}
		return ed25519.NewKeyFromSeed(b), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// Fingerprint is the uppercase hex of the first 16 bytes of SHA-256(pub).
func Fingerprint(pub ed25519.PublicKey) string {
	h := sha256.Sum256(pub)
	return strings.ToUpper(hex.EncodeToString(h[:16]))
}

// FormatFingerprint groups a 32-char fingerprint into 8 blocks of 4.
func FormatFingerprint(fp string) string {
	var parts []string
	for i := 0; i+4 <= len(fp); i += 4 {
		parts = append(parts, fp[i:i+4])
	}
	return strings.Join(parts, "-")
}

// AccountToken is "db1-" + lowercase unpadded base32 of the public key.
func AccountToken(pub ed25519.PublicKey) string {
	return "db1-" + strings.ToLower(b32.EncodeToString(pub))
}

// ParseAccountToken reverses AccountToken.
func ParseAccountToken(s string) (ed25519.PublicKey, error) {
	if !strings.HasPrefix(s, "db1-") {
		return nil, errors.New("token: bad prefix")
	}
	b, err := b32.DecodeString(strings.ToUpper(s[4:]))
	if err != nil {
		return nil, fmt.Errorf("token: %w", err)
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, errors.New("token: bad length")
	}
	return ed25519.PublicKey(b), nil
}
