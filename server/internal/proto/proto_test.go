package proto

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

type HSVec struct {
	ServerSeed  string `json:"server_seed"`
	ServerPub   string `json:"server_pub"`
	ClientSeed  string `json:"client_seed"`
	ClientPub   string `json:"client_pub"`
	ClientNonce string `json:"client_nonce"`
	ServerNonce string `json:"server_nonce"`
	ServerSig   string `json:"server_sig"`
	ClientSig   string `json:"client_sig"`
	Pow         struct {
		Challenge, Nonce string
		Bits             int
		BadNonce         string `json:"bad_nonce"`
	}
}

func d(s string) []byte { b, _ := base64.RawURLEncoding.DecodeString(s); return b }

func load(t *testing.T) HSVec {
	b, err := os.ReadFile("../../../shared/vectors/handshake.json")
	if err != nil {
		t.Fatal(err)
	}
	var v HSVec
	json.Unmarshal(b, &v)
	return v
}

func TestHandshakeVectors(t *testing.T) {
	v := load(t)
	ss, _ := hex.DecodeString(v.ServerSeed)
	cs, _ := hex.DecodeString(v.ClientSeed)
	sk, ck := ed25519.NewKeyFromSeed(ss), ed25519.NewKeyFromSeed(cs)
	if got := ed25519.Sign(sk, ServerAuthMessage(d(v.ClientNonce), d(v.ServerNonce))); string(got) != string(d(v.ServerSig)) {
		t.Error("server sig mismatch")
	}
	if got := ed25519.Sign(ck, ClientAuthMessage(d(v.ServerNonce), d(v.ClientNonce), d(v.ServerPub))); string(got) != string(d(v.ClientSig)) {
		t.Error("client sig mismatch")
	}
	// swapped nonce order must not verify
	if ed25519.Verify(sk.Public().(ed25519.PublicKey), ServerAuthMessage(d(v.ServerNonce), d(v.ClientNonce)), d(v.ServerSig)) {
		t.Error("swapped nonces verified")
	}
}

func TestPowVector(t *testing.T) {
	v := load(t)
	if !PowValid(d(v.Pow.Challenge), d(v.ClientPub), d(v.Pow.Nonce), v.Pow.Bits) {
		t.Error("valid pow rejected")
	}
	if PowValid(d(v.Pow.Challenge), d(v.ClientPub), d(v.Pow.BadNonce), v.Pow.Bits) {
		t.Error("bad pow accepted")
	}
	if PowValid(d(v.Pow.Challenge), d(v.ClientPub), []byte{1, 2}, 0) {
		t.Error("short nonce accepted")
	}
}

func TestB64RoundTrip(t *testing.T) {
	b, _ := json.Marshal(Hello{V: 1, Nonce: B64{0xff, 0x00, 0xfe}})
	var h Hello
	if err := json.Unmarshal(b, &h); err != nil || hex.EncodeToString(h.Nonce) != "ff00fe" {
		t.Fatalf("%s %v", b, err)
	}
}
