package msgsig

import (
	"crypto/ed25519"
	"testing"
)

func FuzzCheck(f *testing.F) {
	f.Add("00112233445566778899aabbccddeeff.1.AAAA", "hi")
	f.Add("..", "")
	pub := ed25519.NewKeyFromSeed(make([]byte, 32)).Public().(ed25519.PublicKey)
	f.Fuzz(func(t *testing.T, sig, body string) {
		if Check(pub, sig, Fields{FP: "FP", Body: body}) {
			t.Fatal("a fuzzed signature checked out")
		}
	})
}
