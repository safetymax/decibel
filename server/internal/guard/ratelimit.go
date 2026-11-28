package guard

import (
	"math"
	"sync"
	"time"
)

// Limiter is a token bucket per key. Each call passes the refill rate, so
// new members can use a slower rate than established ones.
type Limiter struct {
	burst   float64
	now     func() time.Time
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func NewLimiter(burst int, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	return &Limiter{burst: float64(burst), now: now, buckets: map[string]*bucket{}}
}

func (l *Limiter) SetBurst(b int) { l.mu.Lock(); l.burst = float64(b); l.mu.Unlock() }

// Allow takes one token; when empty it returns the wait in ms until the next token.
func (l *Limiter) Allow(key string, perSec float64) (bool, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: t}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+t.Sub(b.last).Seconds()*perSec)
	b.last = t
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	if perSec <= 0 {
		return false, math.MaxInt32
	}
	return false, int64(math.Ceil((1 - b.tokens) / perSec * 1000))
}

// Snapshot returns current token counts (debug page).
func (l *Limiter) Snapshot() map[string]float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make(map[string]float64, len(l.buckets))
	for k, b := range l.buckets {
		out[k] = b.tokens
	}
	return out
}
