package update

import (
	"crypto/ed25519"
	"encoding/base64"
)

// ReleaseKey verifies server release manifests. The private half lives in
// ~/.decibel-signing/server-release.key on the release machine (with an offline backup).
var ReleaseKey = mustKey("gzBPJviDd2nhedSk4pQjstbc76IEy8qwT90QAIc4nFY=")

func mustKey(s string) ed25519.PublicKey {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil
	}
	return b
}
