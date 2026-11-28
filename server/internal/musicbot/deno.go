package musicbot

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// YouTube increasingly needs a JavaScript runtime to hand out audio; yt-dlp uses deno when it has one
// (--js-runtimes). The bot downloads deno's official build next to yt-dlp (checked against the release's
// .sha256sum) the first time, and passes it to yt-dlp. Without it yt-dlp still runs, just less reliably.

var denoRelease = "https://github.com/denoland/deno/releases/latest/download/"

func denoAsset(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "deno-x86_64-unknown-linux-gnu.zip"
	case "linux/arm64":
		return "deno-aarch64-unknown-linux-gnu.zip"
	case "windows/amd64":
		return "deno-x86_64-pc-windows-msvc.zip"
	case "darwin/amd64":
		return "deno-x86_64-apple-darwin.zip"
	case "darwin/arm64":
		return "deno-aarch64-apple-darwin.zip"
	}
	return ""
}

func (y *YTDLP) denoPath() string {
	n := "deno"
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	return filepath.Join(y.BinDir, n)
}

// jsArgs: the yt-dlp arguments that point it at our deno (none until it's downloaded).
func (y *YTDLP) jsArgs() []string {
	if y.BinDir == "" {
		return nil
	}
	if _, err := os.Stat(y.denoPath()); err != nil {
		return nil
	}
	return []string{"--js-runtimes", "deno:" + y.denoPath()}
}

// EnsureDeno downloads deno into <data>/bin unless it's there already.
func (y *YTDLP) EnsureDeno(ctx context.Context) error {
	if _, err := os.Stat(y.denoPath()); err == nil {
		return nil
	}
	name := denoAsset(runtime.GOOS, runtime.GOARCH)
	if name == "" {
		return errors.New("no deno build for this system")
	}
	sums, err := y.get(ctx, denoRelease+name+".sha256sum", 4<<10)
	if err != nil {
		return err
	}
	want := strings.ToLower(strings.Fields(string(sums) + " x")[0])
	if len(want) != 64 {
		return errors.New("deno checksum file unreadable")
	}
	z, err := y.get(ctx, denoRelease+name, 200<<20)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(z); hex.EncodeToString(sum[:]) != want {
		return errors.New("the downloaded deno didn't match its checksum; not used")
	}
	bin, err := unzipOne(z, filepath.Base(y.denoPath()), 300<<20)
	if err != nil {
		return err
	}
	os.MkdirAll(y.BinDir, 0o755)
	tmp := y.denoPath() + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, y.denoPath()); err != nil {
		return err
	}
	log.Printf("musicbot: deno downloaded (%d MB) for yt-dlp", len(bin)>>20)
	return nil
}

// unzipOne returns the file called name from a zip archive (at most max bytes unpacked).
func unzipOne(z []byte, name string, max int64) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return nil, err
	}
	for _, f := range r.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, max+1))
		if err != nil {
			return nil, err
		}
		if int64(len(b)) > max {
			return nil, errors.New("deno archive too big")
		}
		return b, nil
	}
	return nil, errors.New("no " + name + " in the deno archive")
}
