package profile

import (
	"bytes"
	"crypto/ed25519"
	"testing"
)

// Profiles, effects and pictures come from other people: no input may crash the server.
func FuzzProfileVerify(f *testing.F) {
	f.Add([]byte(`{"accent":"#ff8800","name":"Max","server_fp":"FP","updated_at":1,"v":1}`))
	f.Add([]byte(`{"name":"x","effect":{"v":1,"layers":[]},"server_fp":"FP","updated_at":1,"v":1}`))
	f.Add([]byte(`{"v":1,"name":"‮","links":[{"url":"javascript:alert(1)"}],"server_fp":"FP","updated_at":1}`))
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	f.Fuzz(func(t *testing.T, doc []byte) {
		sig := ed25519.Sign(key, append([]byte(SigContext), doc...))
		Verify(doc, sig, key.Public().(ed25519.PublicKey), "FP")
	})
}

func FuzzParseDEF(f *testing.F) {
	f.Add([]byte(`{"v":1,"layers":[{"type":"glow","color":"#ff0000"}]}`))
	f.Add([]byte(`{"v":1,"layers":[{"type":"particles","count":1e9}]}`))
	f.Fuzz(func(t *testing.T, raw []byte) { ParseDEF(raw) })
}

func FuzzPictures(f *testing.F) {
	f.Add([]byte("GIF89a\xff\xff\xff\xff\x00\x00\x00;"))
	f.Add([]byte("\x89PNG\r\n\x1a\n"))
	f.Add([]byte("RIFF\x00\x00\x00\x00WEBPVP8X"))
	f.Fuzz(func(t *testing.T, data []byte) {
		CheckAnimation(data)
		GIFTooBig(bytes.NewReader(data))
	})
}
