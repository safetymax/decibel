// Package directory: community directories. A server that opted in answers /api/listing with a
// listing signed by its own key; a directory is a plain file of such listings that anyone can host
// (Decibel ships none). Readers check every listing's signature and that its key matches the
// fingerprint, so a directory can't point people at a server other than the one that signed.
package directory

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"decibel/internal/ident"
)

// Listing is what a server publishes about itself (opt-in).
type Listing struct {
	V           int      `json:"v"`
	Name        string   `json:"name"`
	About       string   `json:"about"`
	Tags        []string `json:"tags"`
	Lang        string   `json:"lang"`
	Members     int      `json:"members"` // rounded down to tens (privacy)
	Online      int      `json:"online"`  // rounded down to fives
	Link        string   `json:"link"`    // decibel://host:port/?fp=...&i=<public invite>
	Fingerprint string   `json:"fingerprint"`
	Icon        string   `json:"icon,omitempty"` // small data: URL
	At          int64    `json:"at"`             // ms
	Key         string   `json:"key"`            // server public key, base64
	Sig         string   `json:"sig,omitempty"`
}

// Directory is the file people host.
type Directory struct {
	V       int       `json:"v"`
	Name    string    `json:"name"`
	About   string    `json:"about"`
	By      string    `json:"by"`
	At      int64     `json:"at"`
	Entries []Listing `json:"entries"`
}

// Canonical: the listing without sig as JSON with sorted keys, no HTML escaping (the client signs
// and checks the same bytes: JSON.stringify of the key-sorted object).
func Canonical(l Listing) []byte {
	l.Sig = ""
	b, _ := json.Marshal(l)
	var m map[string]any
	json.Unmarshal(b, &m)
	delete(m, "sig")
	return sortedJSON(m)
}

func sortedJSON(v any) []byte {
	var buf bytes.Buffer
	write(&buf, v)
	return buf.Bytes()
}

func write(buf *bytes.Buffer, v any) {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			write(buf, k)
			buf.WriteByte(':')
			write(buf, t[k])
		}
		buf.WriteByte('}')
	case []any:
		buf.WriteByte('[')
		for i, x := range t {
			if i > 0 {
				buf.WriteByte(',')
			}
			write(buf, x)
		}
		buf.WriteByte(']')
	default:
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.Encode(t)
		buf.Write(bytes.TrimRight(b.Bytes(), "\n"))
	}
}

// Sign fills Key, Fingerprint and Sig.
func Sign(priv ed25519.PrivateKey, l Listing) Listing {
	pub := priv.Public().(ed25519.PublicKey)
	l.V = 1
	l.Key = base64.StdEncoding.EncodeToString(pub)
	l.Fingerprint = ident.Fingerprint(pub)
	l.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, Canonical(l)))
	return l
}

// Verify checks the signature, that the key matches the fingerprint, and that the link carries the same fingerprint.
func Verify(l Listing) error {
	pub, err := base64.StdEncoding.DecodeString(l.Key)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("listing has no valid key")
	}
	sig, err := base64.StdEncoding.DecodeString(l.Sig)
	if err != nil || !ed25519.Verify(ed25519.PublicKey(pub), Canonical(l), sig) {
		return errors.New("listing signature doesn't match")
	}
	if ident.Fingerprint(ed25519.PublicKey(pub)) != l.Fingerprint {
		return errors.New("listing key doesn't match its fingerprint")
	}
	if !strings.Contains(l.Link, "fp="+l.Fingerprint) {
		return errors.New("listing link points at another fingerprint")
	}
	return nil
}

// Round hides exact numbers: members to tens, online to fives (small counts stay small).
func Round(members, online int) (int, int) {
	if members >= 10 {
		members = members / 10 * 10
	}
	if online >= 5 {
		online = online / 5 * 5
	}
	return members, online
}
