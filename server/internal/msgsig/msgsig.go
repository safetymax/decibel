// Package msgsig: members sign what they write (docs/superpowers/specs/2026-11-27-message-signing-design.md).
// The writer's client signs; the server checks and stores the signature; other clients check it again, so
// a host can't change a message or write one "from" a member without it showing.
package msgsig

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// What a signature covers. Thread, reply and attachments can't change after sending; an edit signs the
// new body with the same context and its own nonce and time.
type Fields struct {
	Edit    bool
	FP      string // the server's fingerprint (a signature never fits another server)
	Channel int64
	Thread  int64 // 0 = not in a thread
	Nonce   string
	At      int64 // the writer's clock, ms
	ReplyTo int64 // 0 = none
	Hashes  []string
	Body    string
}

// Payload: the exact bytes that are signed.
func Payload(f Fields) []byte {
	kind := "decibel-msg-v1"
	if f.Edit {
		kind = "decibel-msg-edit-v1"
	}
	hs := append([]string{}, f.Hashes...)
	for i := range hs {
		hs[i] = strings.ToLower(hs[i])
	}
	sort.Strings(hs)
	return []byte(fmt.Sprintf("%s\n%s\n%d\n%d\n%s\n%d\n%d\n%s\n%s", kind, f.FP, f.Channel, f.Thread, f.Nonce, f.At, f.ReplyTo, strings.Join(hs, ","), f.Body))
}

// Stored form: "<nonce>.<at>.<base64url signature>".
type Sig struct {
	Nonce string
	At    int64
	Sig   []byte
}

func (s Sig) String() string {
	return s.Nonce + "." + strconv.FormatInt(s.At, 10) + "." + base64.RawURLEncoding.EncodeToString(s.Sig)
}

// Parse reads the stored form; the nonce is 32 hex characters.
func Parse(v string) (Sig, error) {
	p := strings.Split(v, ".")
	if len(p) != 3 {
		return Sig{}, errors.New("bad signature field")
	}
	if _, err := hex.DecodeString(p[0]); err != nil || len(p[0]) != 32 {
		return Sig{}, errors.New("bad nonce")
	}
	at, err := strconv.ParseInt(p[1], 10, 64)
	if err != nil || at <= 0 {
		return Sig{}, errors.New("bad time")
	}
	b, err := base64.RawURLEncoding.DecodeString(p[2])
	if err != nil || len(b) != ed25519.SignatureSize {
		return Sig{}, errors.New("bad signature")
	}
	return Sig{p[0], at, b}, nil
}

// Check: v (stored form) is the writer's signature over f (Nonce and At come from v).
func Check(pub ed25519.PublicKey, v string, f Fields) bool {
	s, err := Parse(v)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	f.Nonce, f.At = s.Nonce, s.At
	return ed25519.Verify(pub, Payload(f), s.Sig)
}

// Sign (bots, tests): the stored form for f signed with key.
func Sign(key ed25519.PrivateKey, f Fields) string {
	return Sig{f.Nonce, f.At, ed25519.Sign(key, Payload(f))}.String()
}
