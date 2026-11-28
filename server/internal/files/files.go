// Package files stores uploads content-addressed by SHA-256 with a total quota.
package files

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"decibel/internal/proto"
	"decibel/internal/store"
)

type Files struct {
	Dir   string
	Store *store.Store
	Quota      func() int64 // total bytes allowed
	UserBudget func() int64 // bytes one key may upload per hour (nil = unlimited)
	Keep       func() []string // hashes that must survive GC although nothing in the database uses them (server icon)
	mu         sync.Mutex
}

var hashRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Path returns the on-disk path for a hash, or "" for an invalid hash.
func (f *Files) Path(hash string) string {
	if !hashRE.MatchString(hash) {
		return ""
	}
	return filepath.Join(f.Dir, hash[:2], hash[2:])
}

// Put reads at most maxBytes from r and stores it. Errors: too_large, storage_full.
func (f *Files) Put(uploader ed25519.PublicKey, r io.Reader, maxBytes int64) (*store.File, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, &proto.Error{Code: "too_large", Msg: "file is larger than this server allows"}
	}
	sum := sha256.Sum256(data)
	file := store.File{Hash: hex.EncodeToString(sum[:]), Size: int64(len(data)), Mime: Sniff(data)}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.UserBudget != nil && f.Store.UploadedSince(uploader, time.Now().Add(-time.Hour).UnixMilli())+file.Size > f.UserBudget() {
		return nil, &proto.Error{Code: "upload_budget", Msg: "you've uploaded a lot in the last hour; try again later"}
	}
	if existing := f.Store.File(file.Hash); existing != nil {
		return existing, f.Store.NoteUpload(file.Hash, file.Size, uploader)
	}
	if f.Store.FilesTotal()+file.Size > f.Quota() {
		return nil, &proto.Error{Code: "storage_full", Msg: "server storage is full"}
	}
	p := f.Path(file.Hash)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, p); err != nil {
		return nil, err
	}
	if err := f.Store.InsertFile(file, uploader); err != nil {
		return nil, err
	}
	return &file, f.Store.NoteUpload(file.Hash, file.Size, uploader)
}

// GC deletes files older than minAge that nothing references (messages, emoji, profiles).
func (f *Files) GC(minAge time.Duration) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	hashes, err := f.Store.UnreferencedFiles(time.Now().Add(-minAge).UnixMilli())
	if err != nil {
		return 0, err
	}
	keep := map[string]bool{}
	if f.Keep != nil {
		for _, h := range f.Keep() {
			keep[h] = true
		}
	}
	n := 0
	for _, h := range hashes {
		if keep[h] {
			continue
		}
		n++
		if err := f.Store.DeleteFile(h); err != nil {
			return 0, err
		}
		os.Remove(f.Path(h))
	}
	return n, nil
}

// Sniff is http.DetectContentType plus audio it doesn't name: Ogg (Vorbis/Opus) and FLAC.
func Sniff(data []byte) string {
	if len(data) >= 4 && string(data[:4]) == "fLaC" {
		return "audio/flac"
	}
	ct := http.DetectContentType(data)
	if ct == "application/ogg" {
		return "audio/ogg"
	}
	return ct
}
