package musicbot

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

func fakeDenoZip(t *testing.T, name string, body []byte) []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, _ := w.Create(name)
	f.Write(body)
	w.Close()
	return b.Bytes()
}

// deno is fetched once, checked against its checksum, and then handed to yt-dlp; a wrong checksum is refused.
func TestDenoDownload(t *testing.T) {
	if denoAsset(runtime.GOOS, runtime.GOARCH) == "" {
		t.Skip("no deno build here")
	}
	y := &YTDLP{BinDir: t.TempDir()}
	exe := strings.TrimPrefix(y.denoPath(), y.BinDir+string(os.PathSeparator))
	z := fakeDenoZip(t, exe, []byte("#!/bin/sh\necho deno\n"))
	good := sha256.Sum256(z)
	sum := hex.EncodeToString(good[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sha256sum") {
			w.Write([]byte(sum + "  x.zip\n"))
			return
		}
		w.Write(z)
	}))
	defer srv.Close()
	old := denoRelease
	denoRelease = srv.URL + "/"
	defer func() { denoRelease = old }()
	// a wrong checksum: refused, nothing kept
	sum = strings.Repeat("0", 64)
	if err := y.EnsureDeno(t.Context()); err == nil || y.jsArgs() != nil {
		t.Fatal("deno with a wrong checksum was used")
	}
	sum = hex.EncodeToString(good[:])
	if err := y.EnsureDeno(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a := y.jsArgs(); len(a) != 2 || a[0] != "--js-runtimes" || a[1] != "deno:"+y.denoPath() {
		t.Fatalf("yt-dlp args %v", a)
	}
	if _, err := unzipOne(fakeDenoZip(t, "other", nil), "deno", 10); err == nil {
		t.Fatal("archive without deno accepted")
	}
}
