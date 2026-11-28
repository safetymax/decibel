package portmap

import (
	"context"
	"os"
	"testing"
	"time"
)

// Asks the real router once: DECIBEL_LIVE_PORTMAP=1 go test -run Live -v ./internal/portmap/
func TestLiveRouter(t *testing.T) {
	if os.Getenv("DECIBEL_LIVE_PORTMAP") != "1" {
		t.Skip("set DECIBEL_LIVE_PORTMAP=1 to ask the real router")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := RunWith(ctx, Options{Port: 7799, Mappers: Default(), Lease: 2 * time.Minute})
	deadline := time.Now().Add(10 * time.Second)
	for s.Status().Updated.IsZero() && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("router answered: %+v", s.Status())
	cancel()
	<-s.Done()
}
