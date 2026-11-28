// Command releasetool: server release signing (tools/release-server.sh).
//
//	releasetool keygen KEYFILE            new ed25519 key (prints the public key for update/key.go)
//	releasetool sign KEYFILE MANIFEST OUT  signs a manifest JSON into latest-server.json
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"decibel/internal/update"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: releasetool keygen KEYFILE | sign KEYFILE MANIFEST OUT")
	}
	switch os.Args[1] {
	case "keygen":
		if _, err := os.Stat(os.Args[2]); err == nil {
			log.Fatal("key exists already; not overwriting")
		}
		pub, priv, _ := ed25519.GenerateKey(rand.Reader)
		if err := os.WriteFile(os.Args[2], []byte(base64.StdEncoding.EncodeToString(priv.Seed())), 0o600); err != nil {
			log.Fatal(err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
	case "sign":
		raw, err := os.ReadFile(os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		seed, err := base64.StdEncoding.DecodeString(string(raw))
		if err != nil || len(seed) != ed25519.SeedSize {
			log.Fatal("bad key file")
		}
		key := ed25519.NewKeyFromSeed(seed)
		var m update.Manifest
		b, err := os.ReadFile(os.Args[3])
		if err != nil {
			log.Fatal(err)
		}
		if err := json.Unmarshal(b, &m); err != nil {
			log.Fatal(err)
		}
		out, err := update.Sign(m, key)
		if err != nil {
			log.Fatal(err)
		}
		if _, err := update.Verify(out, key.Public().(ed25519.PublicKey)); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(os.Args[4], out, 0o644); err != nil {
			log.Fatal(err)
		}
		if !bytesEqual(key.Public().(ed25519.PublicKey), update.ReleaseKey) {
			fmt.Fprintln(os.Stderr, "WARNING: this key is not the one built into the server (internal/update/key.go)")
		}
	default:
		log.Fatal("unknown command")
	}
}

func bytesEqual(a, b []byte) bool { return string(a) == string(b) }
