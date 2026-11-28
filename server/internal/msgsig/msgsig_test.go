package msgsig

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func vectorFields() Fields {
	return Fields{FP: "56475AA75463474C0285DF5DBF2BCAB7", Channel: 3, Thread: 0, Nonce: "00112233445566778899aabbccddeeff", At: 1795800000000, ReplyTo: 41,
		Hashes: []string{"BB" + hex.EncodeToString(make([]byte, 31)), "aa" + hex.EncodeToString(make([]byte, 31))}, Body: "Hello <@everyone>\nzweite Zeile ü"}
}

func TestSignCheck(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	pub := key.Public().(ed25519.PublicKey)
	f := vectorFields()
	v := Sign(key, f)
	if !Check(pub, v, f) {
		t.Fatal("own signature")
	}
	for name, g := range map[string]func(*Fields){
		"body": func(x *Fields) { x.Body += "!" }, "channel": func(x *Fields) { x.Channel = 4 }, "server": func(x *Fields) { x.FP = "00" },
		"reply": func(x *Fields) { x.ReplyTo = 0 }, "files": func(x *Fields) { x.Hashes = x.Hashes[:1] }, "edit": func(x *Fields) { x.Edit = true },
	} {
		h := f
		g(&h)
		if Check(pub, v, h) {
			t.Errorf("changed %s still checks", name)
		}
	}
	other := ed25519.NewKeyFromSeed(append(make([]byte, 31), 1)).Public().(ed25519.PublicKey)
	if Check(other, v, f) || Check(pub, "x.1.y", f) || Check(pub, "", f) {
		t.Fatal("wrong key or junk accepted")
	}
	// Hash order and case don't matter
	h := f
	h.Hashes = []string{f.Hashes[1], f.Hashes[0]}
	if !Check(pub, v, h) {
		t.Fatal("hash order")
	}
}

// The client checks against the same vector (client/src/lib/testdata-msgsig.json). UPDATE_VECTORS=1 rewrites it.
func TestVector(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	f := vectorFields()
	vec := map[string]any{"pub": hex.EncodeToString(key.Public().(ed25519.PublicKey)), "fields": f, "payload": string(Payload(f)), "sig": Sign(key, f)}
	b, _ := json.MarshalIndent(vec, "", "  ")
	p := "../../../client/src/lib/testdata-msgsig.json"
	if os.Getenv("UPDATE_VECTORS") == "1" {
		os.WriteFile(p, append(b, '\n'), 0o644)
	}
	cur, err := os.ReadFile(p)
	if err != nil || string(cur) != string(b)+"\n" {
		t.Fatal("client vector out of date: UPDATE_VECTORS=1 go test ./internal/msgsig")
	}
}
