package voice

import (
	"sync/atomic"
	"time"
)

// Ingress limits: what one sender may push into the relay. Above it, packets are dropped instead of
// being copied to every listener (a modified client could otherwise flood everyone's connection).
const (
	// AudioBytesPerSec: Opus tops out at 510 kbit/s; 512 kbit/s + headers is generous for any voice.
	AudioBytesPerSec = 80_000
	audioBurst       = 40_000
)

// bucket is a token bucket in bytes. One reader goroutine per track uses it (no lock).
type bucket struct {
	rate, burst, tokens float64
	last                time.Time
	dropped             *atomic.Uint64
}

func newBucket(bytesPerSec, burst float64, dropped *atomic.Uint64) *bucket {
	return &bucket{rate: bytesPerSec, burst: burst, tokens: burst, dropped: dropped}
}

func (b *bucket) allow(n int) bool {
	now := time.Now()
	if !b.last.IsZero() {
		b.tokens = min(b.burst, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	}
	b.last = now
	if b.tokens >= float64(n) {
		b.tokens -= float64(n)
		return true
	}
	if b.dropped != nil {
		b.dropped.Add(1)
	}
	return false
}
