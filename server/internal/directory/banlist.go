package directory

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"decibel/internal/ident"
)

// BanList is what a server publishes at /api/banlist: only the bans its moderators chose to share.
type BanList struct {
	V           int        `json:"v"`
	Name        string     `json:"name"`
	Fingerprint string     `json:"fingerprint"`
	Key         string     `json:"key"`
	At          int64      `json:"at"`
	Entries     []BanEntry `json:"entries"`
	Sig         string     `json:"sig,omitempty"`
}

type BanEntry struct {
	Token  string `json:"token"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}

func canonicalAny(v any) []byte {
	b, _ := json.Marshal(v)
	var m map[string]any
	json.Unmarshal(b, &m)
	delete(m, "sig")
	return sortedJSON(m)
}

func SignBanList(priv ed25519.PrivateKey, l BanList) BanList {
	pub := priv.Public().(ed25519.PublicKey)
	l.V, l.Sig = 1, ""
	if l.Entries == nil {
		l.Entries = []BanEntry{}
	}
	l.Key = base64.StdEncoding.EncodeToString(pub)
	l.Fingerprint = ident.Fingerprint(pub)
	l.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, canonicalAny(l)))
	return l
}

// VerifyBanList checks the signature and that the list comes from the server with fingerprint fp.
func VerifyBanList(l BanList, fp string) error {
	pub, err := base64.StdEncoding.DecodeString(l.Key)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("no valid key")
	}
	sig, err := base64.StdEncoding.DecodeString(l.Sig)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(pub), canonicalAny(l), sig) {
		return errors.New("signature doesn't match")
	}
	if got := ident.Fingerprint(ed25519.PublicKey(pub)); got != fp || l.Fingerprint != fp {
		return ErrKeyChanged
	}
	return nil
}

// ErrKeyChanged: the address now answers with another server's key (moved, replaced, or someone in between).
var ErrKeyChanged = errors.New("the server's key changed")

// FetchBanList gets and checks a followed server's list (TLS isn't trusted for identity, the signature is).
func FetchBanList(ctx context.Context, base, fp string) (BanList, error) {
	var l BanList
	if err := getJSON(ctx, base+"/api/banlist", &l); err != nil {
		return l, err
	}
	if err := VerifyBanList(l, fp); err != nil {
		return BanList{}, err
	}
	if len(l.Entries) > 10000 {
		return BanList{}, fmt.Errorf("list too long")
	}
	return l, nil
}
