// Package portmap asks the home router to forward the server's port (UPnP IGD, then NAT-PMP), keeps
// the mapping alive and removes it on shutdown. Nothing outside the local network is contacted.
package portmap

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Status is what the router answered, for /setup and the admin panel.
type Status struct {
	Method       string    `json:"method"` // "upnp" | "natpmp" | "" (none worked yet)
	ExternalIP   string    `json:"external_ip"`
	ExternalPort int       `json:"external_port"`
	UDP          bool      `json:"udp"`
	Err          string    `json:"error"`
	Updated      time.Time `json:"updated"`
}

// Mapping is what the router granted: its public address and the public port (which NAT-PMP may
// choose differently from the requested one).
type Mapping struct {
	ExternalIP   string
	ExternalPort int
	// UDP: the voice port (UDP, same number) is forwarded too.
	UDP bool
}

// Mapper is one way to talk to the router.
type Mapper interface {
	Name() string
	// Map forwards TCP port -> this machine for lease.
	Map(ctx context.Context, port int, lease time.Duration) (Mapping, error)
	Unmap(ctx context.Context, port int) error
}

type Options struct {
	Port    int
	Mappers []Mapper
	Lease   time.Duration // default 1 h; renewed every Lease/2
	Timeout time.Duration // per mapper attempt; default 3 s
}

func (o Options) withDefaults() Options {
	if o.Lease <= 0 {
		o.Lease = time.Hour
	}
	if o.Timeout <= 0 {
		o.Timeout = 3 * time.Second
	}
	return o
}

type Service struct {
	mu     sync.Mutex
	status Status
	done   chan struct{}
}

func (s *Service) Status() Status { s.mu.Lock(); defer s.mu.Unlock(); return s.status }

// Done is closed after shutdown (including the Unmap attempt).
func (s *Service) Done() <-chan struct{} { return s.done }

// Run uses the default mappers and timings.
func Run(ctx context.Context, port int) *Service {
	return RunWith(ctx, Options{Port: port, Mappers: Default()})
}

// RunWith starts mapping in the background; it never blocks the caller.
func RunWith(ctx context.Context, o Options) *Service {
	o = o.withDefaults()
	s := &Service{done: make(chan struct{})}
	go s.loop(ctx, o)
	return s
}

func (s *Service) loop(ctx context.Context, o Options) {
	defer close(s.done)
	var active Mapper
	for {
		active = s.attempt(ctx, o, active)
		wait := o.Lease / 2
		if active == nil {
			wait = min(o.Lease/2, 5*time.Minute) // retry sooner when nothing worked (router rebooted, UPnP turned on)
		}
		select {
		case <-ctx.Done():
			if active != nil {
				uctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				active.Unmap(uctx, o.Port)
				cancel()
			}
			return
		case <-time.After(wait):
		}
	}
}

// attempt renews with the mapper that worked last time, else tries all in order.
func (s *Service) attempt(ctx context.Context, o Options, prev Mapper) Mapper {
	order := o.Mappers
	if prev != nil {
		order = append([]Mapper{prev}, without(o.Mappers, prev)...)
	}
	var errs []string
	for _, m := range order {
		actx, cancel := context.WithTimeout(ctx, o.Timeout)
		mp, err := m.Map(actx, o.Port, o.Lease)
		cancel()
		if err == nil {
			if mp.ExternalPort == 0 {
				mp.ExternalPort = o.Port
			}
			s.set(Status{Method: m.Name(), ExternalIP: mp.ExternalIP, ExternalPort: mp.ExternalPort, UDP: mp.UDP, Updated: time.Now()})
			return m
		}
		errs = append(errs, m.Name()+": "+err.Error())
		if ctx.Err() != nil {
			return nil
		}
	}
	s.set(Status{Err: strings.Join(errs, "; "), Updated: time.Now()})
	return nil
}

func (s *Service) set(st Status) { s.mu.Lock(); s.status = st; s.mu.Unlock() }

func without(ms []Mapper, x Mapper) []Mapper {
	var out []Mapper
	for _, m := range ms {
		if m != x {
			out = append(out, m)
		}
	}
	return out
}

// Static is a Service that always reports st (tests, and hosts that map the port another way).
func Static(st Status) *Service {
	s := &Service{status: st, done: make(chan struct{})}
	close(s.done)
	return s
}
