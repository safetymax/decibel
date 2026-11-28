package voice

import (
	"sync/atomic"
	"testing"
	"time"
)

// A normal voice (Opus ~64 kbit/s, 50 packets a second) always passes; a flood is cut to the limit.
func TestIngressBucket(t *testing.T) {
	var dropped atomic.Uint64
	b := newBucket(AudioBytesPerSec, audioBurst, &dropped)
	b.last = time.Now()
	for i := 0; i < 500; i++ { // 10 s of normal voice, sent in real-time steps
		b.last = b.last.Add(-20 * time.Millisecond)
		if !b.allow(200) {
			t.Fatal("normal voice dropped")
		}
	}
	passed := 0
	for i := 0; i < 10000; i++ { // a burst of 12 MB at once
		if b.allow(1200) {
			passed++
		}
	}
	if passed*1200 > audioBurst+1200 || dropped.Load() == 0 {
		t.Fatalf("flood passed %d bytes", passed*1200)
	}
}
