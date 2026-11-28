package guard

import (
	"testing"
	"time"
)

func TestLimiterBurstThenRejectsWithRetry(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(3, func() time.Time { return now })
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("a", 1); !ok {
			t.Fatalf("burst %d rejected", i)
		}
	}
	ok, retry := l.Allow("a", 1)
	if ok || retry < 900 || retry > 1000 {
		t.Fatalf("want reject ~1000ms, got %v %d", ok, retry)
	}
	if ok, _ := l.Allow("b", 1); !ok {
		t.Fatal("other key affected")
	}
	now = now.Add(1100 * time.Millisecond)
	if ok, _ := l.Allow("a", 1); !ok {
		t.Fatal("not refilled")
	}
}

func TestLimiterSlowerRate(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(1, func() time.Time { return now })
	l.Allow("n", 0.2)
	_, retry := l.Allow("n", 0.2)
	if retry < 4900 {
		t.Fatalf("new member retry %d, want ~5000", retry)
	}
}
