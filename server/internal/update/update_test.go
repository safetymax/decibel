package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.8.1", "0.8.0", true}, {"0.8.0", "0.8.0", false}, {"v1.0.0", "0.9.9", true}, {"0.8.0", "dev", true}, {"0.7.9", "0.8.0", false}, {"0.10.0", "0.9.0", true}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v", c.a, c.b, got)
		}
	}
}

func TestReleaseKeyBuiltIn(t *testing.T) {
	if len(ReleaseKey) != ed25519.PublicKeySize {
		t.Fatal("no release key built in")
	}
}

func TestLatestAndInstall(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	bin := []byte("#!/bin/sh\necho new decibel\n")
	sum := sha256.Sum256(bin)
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	m := Manifest{Version: "0.9.0", Files: map[string]File{Platform(): {URL: srv.URL + "/bin", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(bin))}}}
	signed, _ := Sign(m, priv)
	mux.HandleFunc("/latest.json", func(w http.ResponseWriter, r *http.Request) { w.Write(signed) })
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) { w.Write(bin) })
	mux.HandleFunc("/evil.json", func(w http.ResponseWriter, r *http.Request) {
		_, other, _ := ed25519.GenerateKey(rand.Reader)
		b, _ := Sign(m, other)
		w.Write(b)
	})
	c := &Client{URL: srv.URL + "/latest.json", Pub: pub}
	got, err := c.Latest(context.Background())
	if err != nil || got.Version != "0.9.0" {
		t.Fatalf("latest %v %v", got, err)
	}
	if _, err := (&Client{URL: srv.URL + "/evil.json", Pub: pub}).Latest(context.Background()); err == nil {
		t.Fatal("accepted a manifest signed by another key")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "decibel")
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := c.Install(context.Background(), got, exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != string(bin) {
		t.Fatal("new binary not in place")
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Fatal("old binary not kept")
	}
	// A tampered download is refused and nothing changes.
	bad := *got
	bad.Files = map[string]File{Platform(): {URL: srv.URL + "/bin", SHA256: "00"}}
	if err := c.Install(context.Background(), &bad, exe); err == nil {
		t.Fatal("installed a binary with the wrong checksum")
	}
	if b, _ := os.ReadFile(exe); string(b) != string(bin) {
		t.Fatal("binary changed after a refused install")
	}
}
