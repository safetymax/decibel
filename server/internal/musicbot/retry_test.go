package musicbot

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeFlaky refuses the first `fails` downloads with YouTube's 403, then sends the test tone.
// Each call's arguments are appended to calls.txt.
func fakeFlaky(t *testing.T, fails int) (bin, calls string) {
	tone, _ := filepath.Abs("testdata/tone.webm")
	d := t.TempDir()
	bin, calls = filepath.Join(d, "yt-dlp"), filepath.Join(d, "calls.txt")
	script := `#!/bin/sh
echo "$*" >> '` + calls + `'
n=$(wc -l < '` + calls + `')
if [ "$n" -le ` + string(rune('0'+fails)) + ` ]; then
  echo "ERROR: unable to download video data: HTTP Error 403: Forbidden" >&2; exit 1
fi
cat '` + tone + `'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return
}

func TestOpenStreamRetries403(t *testing.T) {
	old := retryWaits
	retryWaits = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	defer func() { retryWaits = old }()
	tr := Track{ID: "jNQXAC9IVRw"}
	ctx := context.Background()

	// two refusals, then it plays; the last try forces IPv4
	bin, calls := fakeFlaky(t, 2)
	y := &YTDLP{Fixed: bin}
	src, w, first, why, err := y.openStream(ctx, tr)
	if err != nil || w == nil || len(first) == 0 {
		t.Fatalf("no stream after retries: err=%v why=%q", err, why)
	}
	src.Close()
	b, _ := os.ReadFile(calls)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 3 || strings.Contains(lines[1], "--force-ipv4") || !strings.Contains(lines[2], "--force-ipv4") {
		t.Fatalf("tries: %q", lines)
	}

	// three refusals: gives up with YouTube's message
	bin, _ = fakeFlaky(t, 3)
	y = &YTDLP{Fixed: bin}
	_, w, _, why, err = y.openStream(ctx, tr)
	if err != nil || w != nil || !strings.Contains(why, "403") {
		t.Fatalf("want give-up with 403, got w=%v why=%q err=%v", w != nil, why, err)
	}
}

func TestRetryable(t *testing.T) {
	if !retryable("unable to download video data: HTTP Error 403: Forbidden") || retryable("Requested format is not available") || retryable("") {
		t.Fatal("retryable")
	}
}
