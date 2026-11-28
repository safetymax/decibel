package musicbot

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"decibel/botkit/voice"

	"github.com/ProtonMail/go-crypto/openpgp"
)

// yt-dlp does the YouTube side: looking songs up and fetching their audio. The server downloads the
// official build for its system into <data>/bin on first use (checked against the release's SHA2-256SUMS,
// whose signature must come from yt-dlp's signing key pinned here: ytdlp-signing.key)
// and refreshes it weekly, unless the host set a path or has yt-dlp installed.

//go:embed ytdlp-signing.key
var ytdlpKey []byte

// YTDLPKeyFingerprint: yt-dlp's release signing key (github.com/yt-dlp/yt-dlp/blob/master/public.key).
// If yt-dlp ever changes it, a Decibel release has to bring the new one.
const YTDLPKeyFingerprint = "AC0CBBE6848D6A873464AF4E57CF65933B5A7581"

// checkSumsSignature: the checksum file was signed by yt-dlp's pinned key.
func checkSumsSignature(sums, sig []byte) error {
	ring, err := openpgp.ReadArmoredKeyRing(bytes.NewReader(ytdlpKey))
	if err != nil || len(ring) != 1 || strings.ToUpper(hex.EncodeToString(ring[0].PrimaryKey.Fingerprint)) != YTDLPKeyFingerprint {
		return errors.New("pinned key unreadable")
	}
	if _, err := openpgp.CheckDetachedSignature(ring, bytes.NewReader(sums), bytes.NewReader(sig), nil); err != nil {
		return errors.New("bad signature")
	}
	return nil
}

const ytdlpRelease = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"

// assetName is the yt-dlp release file for this system ("" = no standalone build).
func assetName(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "yt-dlp_linux"
	case "linux/arm64":
		return "yt-dlp_linux_aarch64"
	case "linux/arm":
		return "yt-dlp_linux_armv7l"
	case "windows/amd64", "windows/arm64":
		return "yt-dlp.exe"
	case "darwin/amd64", "darwin/arm64":
		return "yt-dlp_macos"
	}
	return ""
}

type YTDLP struct {
	// Path set by the host ([musicbot] ytdlp_path); empty = PATH, then <data>/bin.
	Fixed    string
	BinDir   string
	Client   *http.Client
	mu       sync.Mutex
	status   string
	version  string
	denoOnce sync.Once
}

func (y *YTDLP) local() string {
	n := "yt-dlp"
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	return filepath.Join(y.BinDir, n)
}

// Status is a short line for the admin panel.
func (y *YTDLP) Status() (string, string) {
	y.mu.Lock()
	defer y.mu.Unlock()
	return y.status, y.version
}

func (y *YTDLP) set(status, version string) {
	y.mu.Lock()
	y.status = status
	if version != "" {
		y.version = version
	}
	y.mu.Unlock()
}

// Path returns a usable yt-dlp, downloading it when needed (and refreshing a downloaded one weekly).
func (y *YTDLP) Path(ctx context.Context) (string, error) {
	if y.Fixed != "" {
		y.set("set by the host: "+y.Fixed, "")
		return y.Fixed, nil
	}
	if p, err := exec.LookPath("yt-dlp"); err == nil && !strings.HasPrefix(p, y.BinDir) {
		y.set("installed on this computer: "+p, "")
		return p, nil
	}
	p := y.local()
	if fi, err := os.Stat(p); err == nil {
		if time.Since(fi.ModTime()) > 7*24*time.Hour {
			go y.Update(context.Background()) // keep playing with the current one meanwhile
		} else if y.jsArgs() == nil {
			y.denoOnce.Do(func() {
				go func() {
					if err := y.EnsureDeno(context.Background()); err != nil {
						log.Printf("musicbot: no deno for yt-dlp (%v)", err)
					}
				}()
			})
		}
		return p, nil
	}
	if err := y.Update(ctx); err != nil {
		return "", err
	}
	return p, nil
}

// Update downloads the latest yt-dlp for this system into <data>/bin.
func (y *YTDLP) Update(ctx context.Context) error {
	name := assetName(runtime.GOOS, runtime.GOARCH)
	if name == "" {
		y.set("no yt-dlp build for this system: install yt-dlp yourself", "")
		return errors.New("no yt-dlp build for this system")
	}
	y.set("downloading yt-dlp from github.com/yt-dlp…", "")
	sums, err := y.get(ctx, ytdlpRelease+"SHA2-256SUMS", 1<<20)
	if err != nil {
		y.set("could not download yt-dlp: "+err.Error(), "")
		return err
	}
	sig, err := y.get(ctx, ytdlpRelease+"SHA2-256SUMS.sig", 64<<10)
	if err != nil {
		y.set("could not download yt-dlp: "+err.Error(), "")
		return err
	}
	if err := checkSumsSignature(sums, sig); err != nil {
		y.set("the yt-dlp release isn't signed by yt-dlp's key; not used ("+err.Error()+")", "")
		return err
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == name {
			want = f[0]
		}
	}
	if want == "" {
		y.set("yt-dlp checksums don't list "+name, "")
		return errors.New("no checksum for " + name)
	}
	bin, err := y.get(ctx, ytdlpRelease+name, 200<<20)
	if err != nil {
		y.set("could not download yt-dlp: "+err.Error(), "")
		return err
	}
	if sum := sha256.Sum256(bin); hex.EncodeToString(sum[:]) != strings.ToLower(want) {
		y.set("the downloaded yt-dlp didn't match its checksum; not used", "")
		return errors.New("yt-dlp checksum mismatch")
	}
	os.MkdirAll(y.BinDir, 0o755)
	tmp := y.local() + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, y.local()); err != nil {
		return err
	}
	if err := y.EnsureDeno(ctx); err != nil {
		log.Printf("musicbot: no deno for yt-dlp (%v); YouTube may refuse some songs", err)
	}
	v := y.Version(ctx)
	y.set("downloaded "+time.Now().Format("2006-01-02"), v)
	return nil
}

func (y *YTDLP) get(ctx context.Context, url string, max int64) ([]byte, error) {
	c := y.Client
	if c == nil {
		c = &http.Client{Timeout: 3 * time.Minute}
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "decibel-server")
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("github answered %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, max))
}

// Version asks yt-dlp for its version ("" when it doesn't run).
func (y *YTDLP) Version(ctx context.Context) string {
	p := y.Fixed
	if p == "" {
		if lp, err := exec.LookPath("yt-dlp"); err == nil {
			p = lp
		} else {
			p = y.local()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, "--version").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Track is one song in the queue.
type Track struct {
	ID       string // YouTube video id
	Title    string
	Duration int // seconds (0 = unknown / live)
	Channel  string
	By       string // who asked for it (member token)
}

func (t Track) URL() string { return "https://www.youtube.com/watch?v=" + t.ID }

// Lookup turns a link or search words into tracks (a playlist link gives up to max tracks).
func (y *YTDLP) Lookup(ctx context.Context, query string, max int) ([]Track, error) {
	p, err := y.Path(ctx)
	if err != nil {
		return nil, err
	}
	target := query
	args := append([]string{"--ignore-config", "--no-warnings", "--skip-download", "--flat-playlist", "--playlist-end", strconv.Itoa(max),
		"--print", "%(id)s\t%(duration)s\t%(channel,uploader)s\t%(title)s"}, y.jsArgs()...)
	search := !strings.HasPrefix(query, "https://")
	if search {
		// several results: the first hit is sometimes not a video (a movie shelf, a channel)
		target = "ytsearch5:" + query
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, p, append(args, "--", target)...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, errors.New(firstLine(string(ee.Stderr)))
		}
		return nil, err
	}
	var ts []Track
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.SplitN(line, "\t", 4)
		if len(f) != 4 || !ytID(f[0]) {
			continue
		}
		d, _ := strconv.ParseFloat(f[1], 64)
		ch := f[2]
		if ch == "NA" {
			ch = ""
		}
		ts = append(ts, Track{ID: f[0], Duration: int(d), Channel: ch, Title: strings.TrimSpace(f[3])})
	}
	if len(ts) == 0 {
		return nil, errors.New("nothing found")
	}
	if search {
		ts = ts[:1] // the best video match
	}
	return ts, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "ERROR: ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func ytID(s string) bool {
	if len(s) != 11 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// Stream starts yt-dlp writing the track's Opus/WebM audio (YouTube format 251) to the returned reader.
func (y *YTDLP) Stream(ctx context.Context, t Track, extra ...string) (io.ReadCloser, error) {
	p, err := y.Path(ctx)
	if err != nil {
		return nil, err
	}
	args := append(append([]string{"--ignore-config", "--no-warnings", "--quiet", "--no-playlist"}, y.jsArgs()...), extra...)
	args = append(args, "-f", "251/bestaudio[acodec=opus][ext=webm]", "-o", "-", "--", t.URL())
	return start(ctx, nil, p, args...)
}

// retryWaits: pauses before the 2nd and 3rd try when YouTube refuses a download.
// YouTube answers some requests with "HTTP Error 403" at random (the same video works
// seconds later), so a fresh extraction usually fixes it. The last try forces IPv4,
// since 403s are more common over IPv6.
var retryWaits = []time.Duration{time.Second, 2 * time.Second}

// openStream starts the Opus stream and reads its first frame, retrying refused downloads.
// w == nil (with why = yt-dlp's complaint) means the video has no Opus audio or kept failing.
func (y *YTDLP) openStream(ctx context.Context, t Track) (src io.ReadCloser, w *voice.WebM, first []byte, why string, err error) {
	for try := 0; ; try++ {
		var extra []string
		if try > 0 && try == len(retryWaits) {
			extra = []string{"--force-ipv4"}
		}
		if src, err = y.Stream(ctx, t, extra...); err != nil {
			return nil, nil, nil, "", err
		}
		w = voice.NewWebM(src)
		first, err = w.Next()
		if err == nil && w.HasOpus() {
			if try > 0 {
				log.Printf("musicbot: %s played on try %d", t.ID, try+1)
			}
			return src, w, first, "", nil
		}
		why = ""
		if pr, ok := src.(*procReader); ok {
			why = pr.Err()
		}
		src.Close()
		log.Printf("musicbot: %s try %d failed: %s", t.ID, try+1, why)
		if !retryable(why) || try >= len(retryWaits) || ctx.Err() != nil {
			return nil, nil, nil, why, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil, nil, why, nil
		case <-time.After(retryWaits[try]):
		}
	}
}

// retryable: errors that a fresh try can fix (refusals, network trouble), not "no such format".
func retryable(why string) bool {
	w := strings.ToLower(why)
	for _, s := range []string{"403", "forbidden", "unable to download", "timed out", "connection", "reloaded", "429"} {
		if strings.Contains(w, s) {
			return true
		}
	}
	return false
}

// HasFFmpeg: ffmpeg is installed, so videos without Opus audio can be converted (StreamConverted).
func HasFFmpeg() bool { _, err := exec.LookPath("ffmpeg"); return err == nil }

// StreamConverted fetches the best audio and has ffmpeg turn it into Opus/WebM (videos without format 251).
func (y *YTDLP) StreamConverted(ctx context.Context, t Track) (io.ReadCloser, error) {
	p, err := y.Path(ctx)
	if err != nil {
		return nil, err
	}
	src, err := start(ctx, nil, p, append(append([]string{"--ignore-config", "--no-warnings", "--quiet", "--no-playlist"}, y.jsArgs()...), "-f", "bestaudio/best", "-o", "-", "--", t.URL())...)
	if err != nil {
		return nil, err
	}
	conv, err := start(ctx, src, "ffmpeg", "-loglevel", "error", "-i", "pipe:0", "-vn", "-c:a", "libopus", "-b:a", "128k", "-ar", "48000", "-f", "webm", "pipe:1")
	if err != nil {
		src.Close()
		return nil, err
	}
	conv.(*procReader).also = src
	return conv, nil
}

func start(ctx context.Context, stdin io.Reader, name string, args ...string) (io.ReadCloser, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	ownGroup(cmd)
	cmd.Cancel = func() error { killGroup(cmd); return nil }
	// Never wait forever for its output pipes after it ended (a leftover child could hold them).
	cmd.WaitDelay = 3 * time.Second
	cmd.Stdin = stdin
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr strings.Builder
	cmd.Stderr = &limitWriter{w: &stderr, n: 4096}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &procReader{r: bufio.NewReaderSize(out, 256<<10), cmd: cmd, stderr: &stderr}, nil
}

type procReader struct {
	also   io.Closer // the process feeding this one, if any
	r      *bufio.Reader
	cmd    *exec.Cmd
	stderr *strings.Builder
	once   sync.Once
}

func (p *procReader) Read(b []byte) (int, error) { return p.r.Read(b) }

func (p *procReader) Close() error {
	p.once.Do(func() {
		killGroup(p.cmd)
		p.cmd.Wait()
		if p.also != nil {
			p.also.Close()
		}
	})
	return nil
}

// Err is yt-dlp's complaint, if it had one.
func (p *procReader) Err() string { return firstLine(p.stderr.String()) }

type limitWriter struct {
	w io.Writer
	n int
}

func (l *limitWriter) Write(b []byte) (int, error) {
	if l.n > 0 {
		k := min(len(b), l.n)
		l.w.Write(b[:k])
		l.n -= k
	}
	return len(b), nil
}
