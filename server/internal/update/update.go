// Package update: server self-update from the public releases repo. The manifest
// (latest-server.json) is signed with the server release key (ed25519, public half below);
// binaries are checked against the SHA-256 in the signed manifest. Nothing is fetched unless the
// host opens the Updates page or presses Update (no background calls).
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ManifestURL is where the newest server release is described (a fixed release tag).
const ManifestURL = "https://github.com/safetymax/decibel-releases/releases/download/server-latest/latest-server.json"

// File is one binary of a release.
type File struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Manifest describes a server release.
type Manifest struct {
	Version string          `json:"version"`
	Date    string          `json:"date"`
	Notes   string          `json:"notes"`
	Files   map[string]File `json:"files"` // "linux-amd64", "windows-amd64", ...
}

// Signed is what latest-server.json holds: the manifest bytes and their signature.
type Signed struct {
	Manifest string `json:"manifest"` // base64 of the manifest JSON
	Sig      string `json:"sig"`      // base64 ed25519 signature of those bytes
}

// Platform is this binary's key in Manifest.Files. The Windows background build (no console
// window, used by the Windows installer) is "windows-amd64-gui", so it updates to itself.
func Platform() string { return runtime.GOOS + "-" + runtime.GOARCH + variant }

// Sign makes the signed file (release tool).
func Sign(m Manifest, key ed25519.PrivateKey) ([]byte, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(Signed{Manifest: base64.StdEncoding.EncodeToString(b), Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(key, b))}, "", "  ")
}

// Verify checks the signature and returns the manifest.
func Verify(data []byte, pub ed25519.PublicKey) (*Manifest, error) {
	var s Signed
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("the update file is damaged: %w", err)
	}
	b, err1 := base64.StdEncoding.DecodeString(s.Manifest)
	sig, err2 := base64.StdEncoding.DecodeString(s.Sig)
	if err1 != nil || err2 != nil || !ed25519.Verify(pub, b, sig) {
		return nil, errors.New("the update file is not signed by Decibel's release key; not using it")
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// Client fetches and installs updates. Zero value = the real releases repo and key.
type Client struct {
	URL  string
	Pub  ed25519.PublicKey
	HTTP *http.Client
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

func (c *Client) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "decibel-server")
	res, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s answered %d", url, res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

// Latest downloads and verifies the newest manifest.
func (c *Client) Latest(ctx context.Context) (*Manifest, error) {
	u := c.URL
	if u == "" {
		u = ManifestURL
	}
	pub := c.Pub
	if pub == nil {
		pub = ReleaseKey
	}
	b, err := c.get(ctx, u, 1<<20)
	if err != nil {
		return nil, err
	}
	return Verify(b, pub)
}

// Install downloads this platform's binary, checks it and puts it in place of exe (the old one
// stays next to it as <exe>.old). Restart afterwards.
func (c *Client) Install(ctx context.Context, m *Manifest, exe string) error {
	f, ok := m.Files[Platform()]
	if !ok {
		return fmt.Errorf("version %s has no build for %s", m.Version, Platform())
	}
	b, err := c.get(ctx, f.URL, 512<<20)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != strings.ToLower(f.SHA256) {
		return errors.New("the download doesn't match the signed checksum; not installing it")
	}
	dir := filepath.Dir(exe)
	tmp := filepath.Join(dir, "."+filepath.Base(exe)+".new")
	if err := os.WriteFile(tmp, b, 0o755); err != nil {
		return fmt.Errorf("can't write next to the program (%s): %w", dir, err)
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	return nil
}

// Newer reports whether version a is newer than b ("0.8.1" > "0.8.0"; unknown/dev counts as old).
func Newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	for i, s := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(s)
	}
	return out
}
