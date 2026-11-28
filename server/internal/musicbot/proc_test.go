//go:build !windows

package musicbot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The standalone yt-dlp runs as a child of its own unpacker. Closing a stream must end both, even
// when the child is blocked writing audio nobody reads (2026-11-27: the music bot hung here after a stop).
func TestCloseKillsChildren(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fake")
	os.WriteFile(p, []byte("#!/bin/sh\n( while true; do head -c 65536 /dev/zero; done ) &\nwait\n"), 0o755)
	r, err := start(context.Background(), nil, p)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1024)
	r.Read(buf) // it's running and writing
	time.Sleep(200 * time.Millisecond)
	done := make(chan struct{})
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close hung on a child process that kept the output open")
	}
}
