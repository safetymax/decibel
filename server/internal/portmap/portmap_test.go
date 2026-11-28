package portmap

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fake struct {
	name    string
	ip      string
	extPort int // 0: same as the requested port
	err     error
	block   bool // Map blocks until its context ends
	mu      sync.Mutex
	maps    int
	unmaps  int
	lastTTL time.Duration
}

func (f *fake) Name() string { return f.name }
func (f *fake) Map(ctx context.Context, port int, lease time.Duration) (Mapping, error) {
	f.mu.Lock()
	f.maps++
	f.lastTTL = lease
	f.mu.Unlock()
	if f.block {
		<-ctx.Done()
		return Mapping{}, ctx.Err()
	}
	ext := f.extPort
	if ext == 0 {
		ext = port
	}
	return Mapping{ExternalIP: f.ip, ExternalPort: ext}, f.err
}
func (f *fake) Unmap(ctx context.Context, port int) error {
	f.mu.Lock()
	f.unmaps++
	f.mu.Unlock()
	return nil
}
func (f *fake) counts() (int, int) { f.mu.Lock(); defer f.mu.Unlock(); return f.maps, f.unmaps }

func waitStatus(t *testing.T, s *Service, ok func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := s.Status(); ok(st) {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("status never matched: %+v", s.Status())
	return Status{}
}

func TestFirstSuccessWins(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := &fake{name: "upnp", ip: "203.0.113.5"}, &fake{name: "natpmp", ip: "198.51.100.1"}
	st := waitStatus(t, RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{a, b}}), func(s Status) bool { return s.Method != "" })
	if st.Method != "upnp" || st.ExternalIP != "203.0.113.5" || st.ExternalPort != 7700 || st.Err != "" {
		t.Fatalf("status %+v", st)
	}
	if n, _ := b.counts(); n != 0 {
		t.Fatal("second mapper should not be tried")
	}
}

func TestFallsBackOnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := &fake{name: "upnp", err: errors.New("no IGD")}, &fake{name: "natpmp", ip: "198.51.100.1"}
	st := waitStatus(t, RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{a, b}}), func(s Status) bool { return s.Method != "" })
	if st.Method != "natpmp" || st.ExternalIP != "198.51.100.1" {
		t.Fatalf("status %+v", st)
	}
}

func TestAllFailReportsEveryError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := &fake{name: "upnp", err: errors.New("no IGD")}, &fake{name: "natpmp", err: errors.New("no gateway")}
	st := waitStatus(t, RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{a, b}}), func(s Status) bool { return s.Err != "" })
	if st.Method != "" || st.Err != "upnp: no IGD; natpmp: no gateway" {
		t.Fatalf("status %+v", st)
	}
}

func TestRenewsBeforeLeaseEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &fake{name: "upnp", ip: "203.0.113.5"}
	RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{a}, Lease: 200 * time.Millisecond})
	time.Sleep(450 * time.Millisecond)
	if n, _ := a.counts(); n < 3 { // at 0, ~100ms, ~200ms, ~300ms, ~400ms
		t.Fatalf("Map called %d times in 450ms with a 200ms lease", n)
	}
}

func TestUnmapsOnShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	a := &fake{name: "upnp", ip: "203.0.113.5"}
	s := RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{a}})
	waitStatus(t, s, func(s Status) bool { return s.Method != "" })
	cancel()
	select {
	case <-s.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("service did not stop")
	}
	if _, u := a.counts(); u != 1 {
		t.Fatalf("Unmap called %d times", u)
	}
}

func TestSlowMapperTimesOut(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	slow, ok := &fake{name: "upnp", block: true}, &fake{name: "natpmp", ip: "198.51.100.1"}
	start := time.Now()
	st := waitStatus(t, RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{slow, ok}, Timeout: 100 * time.Millisecond}), func(s Status) bool { return s.Method != "" })
	if st.Method != "natpmp" || time.Since(start) > time.Second {
		t.Fatalf("status %+v after %v", st, time.Since(start))
	}
}

func TestDefaultTimeoutIsAtMost3s(t *testing.T) {
	if o := (Options{}).withDefaults(); o.Timeout <= 0 || o.Timeout > 3*time.Second || o.Lease != time.Hour {
		t.Fatalf("defaults %+v", o)
	}
}

func TestReportsThePortTheRouterAssigned(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &fake{name: "natpmp", ip: "198.51.100.1", extPort: 17700} // NAT-PMP may hand out another port
	st := waitStatus(t, RunWith(ctx, Options{Port: 7700, Mappers: []Mapper{a}}), func(s Status) bool { return s.Method != "" })
	if st.ExternalPort != 17700 {
		t.Fatalf("status %+v", st)
	}
}
