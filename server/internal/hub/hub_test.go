package hub_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"decibel/internal/hub"
	"decibel/internal/hub/hubtest"
	"decibel/internal/proto"
	"github.com/coder/websocket"
)

type stubPolicy struct{ banned ed25519.PublicKey }

func (p stubPolicy) Admit(s *hub.Session, j *proto.Join, ch []byte) error {
	if p.banned != nil && bytes.Equal(s.Key(), p.banned) {
		return proto.Err("banned", "you are banned")
	}
	return nil
}
func (stubPolicy) Welcome(s *hub.Session) any                        { return map[string]string{"hi": "there"} }
func (stubPolicy) CanView(k ed25519.PublicKey, channelID int64) bool { return true }
func (stubPolicy) Closed(s *hub.Session)                             {}
func (stubPolicy) Presence(k ed25519.PublicKey, online bool)         {}
func (stubPolicy) AdmitCourier(s *hub.Session) error                 { return nil }

func newHub(t *testing.T, pol hub.Policy) (*hub.Hub, *httptest.Server) {
	key := ed25519.NewKeyFromSeed(hubtest.Seed(7))
	h := hub.New(key, "Test", 4, pol)
	h.Register("echo", func(s *hub.Session, d json.RawMessage) (any, error) { return d, nil })
	h.Register("shout", func(s *hub.Session, d json.RawMessage) (any, error) {
		h.Broadcast(1, "shouted", d)
		return struct{}{}, nil
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return h, srv
}

func TestHandshakeAndEcho(t *testing.T) {
	_, srv := newHub(t, stubPolicy{})
	c, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(c.Welcome), `"hi":"there"`) || !strings.Contains(string(c.Welcome), `"session_token"`) {
		t.Fatalf("welcome: %s", c.Welcome)
	}
	r, err := c.Request("echo", map[string]int{"x": 1})
	if err != nil || string(r) != `{"x":1}` {
		t.Fatalf("echo %s %v", r, err)
	}
}

func TestBannedKeyGetsBannedError(t *testing.T) {
	banned := ed25519.NewKeyFromSeed(hubtest.Seed(2)).Public().(ed25519.PublicKey)
	_, srv := newHub(t, stubPolicy{banned: banned})
	_, e := hubtest.Dial(t, srv.URL, hubtest.Seed(2), &proto.Join{})
	if e == nil || e.Code != "banned" {
		t.Fatalf("want banned, got %v", e)
	}
}

func TestUnknownTypeIsError(t *testing.T) {
	_, srv := newHub(t, stubPolicy{})
	c, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
	if _, e := c.Request("nope", nil); e == nil || e.Code != "unknown_type" {
		t.Fatalf("got %v", e)
	}
}

func TestSameKeyTwoSessionsBothReceive(t *testing.T) {
	_, srv := newHub(t, stubPolicy{})
	a, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
	b, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
	if _, e := a.Request("shout", "hey"); e != nil {
		t.Fatal(e)
	}
	for _, c := range []*hubtest.Client{a, b} {
		if d, ok := c.Next("shouted", 2*time.Second); !ok || string(d) != `"hey"` {
			t.Fatalf("session missed broadcast: %s", d)
		}
	}
}

func TestFuzzedFramesNeverCrash(t *testing.T) {
	_, srv := newHub(t, stubPolicy{})
	good, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(3), &proto.Join{})
	cases := [][]byte{
		[]byte("{not json"), []byte(`{"t":5}`), []byte(`[]`), []byte(`{"t":"echo","id":"x"}`),
		[]byte(`{"t":"echo","id":1,"d":` + strings.Repeat("[", 5000) + `}`),
		bytes.Repeat([]byte("a"), 300<<10),
	}
	for i, raw := range cases {
		c, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(byte(10+i)), &proto.Join{})
		c.WriteRaw(raw)
		select {
		case <-c.Closed:
		case <-time.After(3 * time.Second):
			t.Fatalf("case %d: session not closed", i)
		}
	}
	if _, e := good.Request("echo", 1); e != nil {
		t.Fatalf("hub stopped serving others: %v", e)
	}
}

func TestRejectsBadClientSig(t *testing.T) {
	// A client signing with the wrong context must be rejected: covered by dialing
	// with a tampered signature via the raw protocol.
	_, srv := newHub(t, stubPolicy{})
	if e := hubtest.DialBadSig(t, srv.URL); e == nil || e.Code != "bad_sig" {
		t.Fatalf("want bad_sig, got %v", e)
	}
}

type presPolicy struct {
	stubPolicy
	ev chan bool
}

func (p presPolicy) Presence(k ed25519.PublicKey, online bool) { p.ev <- online }

// Reconnects overlap (new session opens before the old one closes): presence must
// say online once and offline only when the last session goes.
func TestPresenceTransitionsOnlyOnFirstAndLast(t *testing.T) {
	pol := presPolicy{ev: make(chan bool, 16)}
	_, srv := newHub(t, pol)
	want := func(v bool) {
		t.Helper()
		select {
		case got := <-pol.ev:
			if got != v {
				t.Fatalf("presence %v, want %v", got, v)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no presence event, want %v", v)
		}
	}
	none := func() {
		t.Helper()
		select {
		case got := <-pol.ev:
			t.Fatalf("unexpected presence %v", got)
		case <-time.After(200 * time.Millisecond):
		}
	}
	a, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
	want(true)
	b, _ := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
	none()
	a.Close()
	none()
	b.Close()
	want(false)
}

// Sockets that never finish the handshake are capped per IP; a silent one is dropped after HelloTimeout;
// a real client still gets in once they're gone.
func TestPendingHandshakesCapped(t *testing.T) {
	hub.ExemptLoopback, hub.MaxPendingPerIP, hub.HelloTimeout = false, 3, 700*time.Millisecond
	defer func() { hub.ExemptLoopback, hub.MaxPendingPerIP, hub.HelloTimeout = true, 16, 15*time.Second }()
	_, srv := newHub(t, stubPolicy{})
	ws := "ws" + strings.TrimPrefix(srv.URL, "http")
	ctx := context.Background()
	var silent []*websocket.Conn
	for i := 0; i < 3; i++ {
		c, _, err := websocket.Dial(ctx, ws, nil)
		if err != nil {
			t.Fatalf("socket %d refused: %v", i, err)
		}
		silent = append(silent, c)
	}
	if _, res, err := websocket.Dial(ctx, ws, nil); err == nil || res == nil || res.StatusCode != 429 {
		t.Fatalf("4th pending socket from one IP: %v %v", err, res)
	}
	// the silent ones time out, then a real client joins
	time.Sleep(time.Second)
	for _, c := range silent {
		if _, _, err := c.Read(ctx); err == nil {
			t.Fatal("silent socket still open")
		}
	}
	if _, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{}); e != nil {
		t.Fatalf("real client after the flood: %v", e)
	}
}

// One account holds at most MaxSessionsPerKey connections: a new one closes the oldest.
func TestSessionsPerKeyCapped(t *testing.T) {
	hub.MaxSessionsPerKey = 3
	defer func() { hub.MaxSessionsPerKey = 10 }()
	h, srv := newHub(t, stubPolicy{})
	var cs []*hubtest.Client
	for i := 0; i < 4; i++ {
		c, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{})
		if e != nil {
			t.Fatal(e)
		}
		cs = append(cs, c)
		time.Sleep(20 * time.Millisecond)
	}
	key := ed25519.NewKeyFromSeed(hubtest.Seed(1)).Public().(ed25519.PublicKey)
	for i := 0; i < 50 && len(h.SessionsFor(key)) > 3; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if n := len(h.SessionsFor(key)); n != 3 {
		t.Fatalf("%d sessions for one account", n)
	}
	if _, e := cs[3].Request("echo", map[string]any{"x": 1}); e != nil {
		t.Fatalf("the newest connection was closed: %v", e)
	}
}
