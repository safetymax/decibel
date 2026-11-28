package files

import (
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"decibel/internal/proto"
	"decibel/internal/store"
)

func newFiles(t *testing.T, quota int64) *Files {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return &Files{Dir: filepath.Join(dir, "files"), Store: st, Quota: func() int64 { return quota }}
}

var me = ed25519.PublicKey(make([]byte, 32))

func code(err error) string {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func TestUploadDedupsByHash(t *testing.T) {
	f := newFiles(t, 1000)
	a, err := f.Put(me, strings.NewReader("hello world"), 100)
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.Put(me, strings.NewReader("hello world"), 100)
	if err != nil || a.Hash != b.Hash {
		t.Fatalf("dedup failed %v", err)
	}
	if f.Store.FilesTotal() != 11 {
		t.Fatalf("total %d", f.Store.FilesTotal())
	}
	if _, err := os.Stat(f.Path(a.Hash)); err != nil {
		t.Fatal(err)
	}
	if a.Hash != "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9" {
		t.Fatalf("hash %s", a.Hash)
	}
}

func TestTooLarge(t *testing.T) {
	f := newFiles(t, 1000)
	if _, err := f.Put(me, strings.NewReader(strings.Repeat("x", 101)), 100); code(err) != "too_large" {
		t.Fatalf("got %v", err)
	}
}

func TestQuotaExceededRejectsCleanly(t *testing.T) {
	f := newFiles(t, 20)
	old, err := f.Put(me, strings.NewReader(strings.Repeat("a", 15)), 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Put(me, strings.NewReader(strings.Repeat("b", 10)), 100); code(err) != "storage_full" {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(f.Path(old.Hash)); err != nil {
		t.Fatal("old file gone")
	}
	if _, err := f.Put(me, strings.NewReader(strings.Repeat("a", 15)), 100); err != nil {
		t.Fatal("re-upload of existing file should dedup even when full")
	}
}

func TestBadHashPathRejected(t *testing.T) {
	f := newFiles(t, 1000)
	if f.Path("../../etc/passwd") != "" || f.Path("zz") != "" {
		t.Fatal("path traversal")
	}
}

func TestSniffAudio(t *testing.T) {
	if got := Sniff([]byte("fLaC\x00\x00\x00\x22rest")); got != "audio/flac" {
		t.Errorf("flac: %s", got)
	}
	if got := Sniff([]byte("OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00rest")); got != "audio/ogg" {
		t.Errorf("ogg: %s", got)
	}
	if got := Sniff([]byte("\x89PNG\r\n\x1a\n0000")); got != "image/png" {
		t.Errorf("png: %s", got)
	}
}
