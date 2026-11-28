package voice

import (
	"io"
	"os"
	"testing"
	"time"
)

func TestWebMOpus(t *testing.T) {
	f, err := os.Open("testdata/tone.webm") // ffmpeg -f lavfi -i sine=f=440:d=2 -c:a libopus -b:a 32k tone.webm
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := NewWebM(f)
	var n int
	var total time.Duration
	for {
		p, err := w.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		n++
		total += OpusDuration(p)
	}
	if !w.opus || n < 90 || total < 1900*time.Millisecond || total > 2200*time.Millisecond {
		t.Fatalf("opus=%v packets=%d total=%v", w.opus, n, total)
	}
}

func TestOpusDuration(t *testing.T) {
	if d := OpusDuration([]byte{0xFC}); d != 20*time.Millisecond { // CELT FB 20 ms, code 0
		t.Fatal(d)
	}
	if d := OpusDuration([]byte{0xFD}); d != 40*time.Millisecond { // two frames
		t.Fatal(d)
	}
	if d := OpusDuration([]byte{0x18}); d != 60*time.Millisecond { // SILK NB 60 ms
		t.Fatal(d)
	}
}
