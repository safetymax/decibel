package musicbot

import (
	"context"
	"os"
	"testing"
	"time"

	"decibel/botkit/voice"
)

// Real YouTube + real yt-dlp download (DECIBEL_NET_TESTS=1; needs internet). Checks the whole path the
// bot uses: download yt-dlp (checksum), look up a song, stream format 251 and read Opus packets.
func TestRealYouTube(t *testing.T) {
	if os.Getenv("DECIBEL_NET_TESTS") == "" {
		t.Skip("set DECIBEL_NET_TESTS=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	bin := os.Getenv("DECIBEL_YTDLP_DIR")
	if bin == "" {
		bin = t.TempDir()
	}
	y := &YTDLP{BinDir: bin}
	if _, err := os.Stat(y.local()); err != nil {
		if err := y.Update(ctx); err != nil {
			t.Fatal(err)
		}
	}
	t.Log(y.Status())
	ts, err := y.Lookup(ctx, "https://www.youtube.com/watch?v=jNQXAC9IVRw", 1)
	if err != nil || len(ts) != 1 || ts[0].ID != "jNQXAC9IVRw" {
		t.Fatalf("lookup: %v %+v", err, ts)
	}
	t.Logf("%+v", ts[0])
	if s, err := y.Lookup(ctx, "big buck bunny blender", 1); err != nil || len(s) != 1 {
		t.Fatalf("search: %v", err)
	}
	src, err := y.Stream(ctx, ts[0])
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	w := voice.NewWebM(src)
	var n int
	var total time.Duration
	for {
		p, err := w.Next()
		if err != nil {
			break
		}
		n++
		total += voice.OpusDuration(p)
	}
	if !w.HasOpus() || total < 15*time.Second {
		t.Fatalf("opus=%v packets=%d audio=%v err=%s", w.HasOpus(), n, total, src.(*procReader).Err())
	}
	t.Logf("%d packets, %v of audio", n, total)
}

func TestRealSpotify(t *testing.T) {
	if os.Getenv("DECIBEL_NET_TESTS") == "" {
		t.Skip("set DECIBEL_NET_TESTS=1")
	}
	q, err := SpotifySearch(context.Background(), nil, "4cOdK2wGLETKBW3PvgPWqT")
	if err != nil || q != "Rick Astley - Never Gonna Give You Up" {
		t.Fatalf("%q %v", q, err)
	}
}
