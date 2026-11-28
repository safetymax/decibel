// Package hubtest is a protocol client for tests: it performs the real
// handshake (including proof-of-work) against a running hub.
package hubtest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"decibel/internal/proto"

	"github.com/coder/websocket"
)

type Client struct {
	t       testing.TB
	Conn    *websocket.Conn
	Key     ed25519.PrivateKey
	Hello   proto.ServerHello
	Welcome json.RawMessage
	mu      sync.Mutex
	nextID  int64
	frames  chan proto.Frame
	pending []proto.Frame // pushes seen while waiting for a reply
	Closed  chan websocket.StatusCode
}

func Seed(b byte) []byte { s := make([]byte, 32); for i := range s { s[i] = b }; return s }

// Dial connects and authenticates. On an auth error it returns the error frame payload.
func Dial(t testing.TB, url string, seed []byte, join *proto.Join) (*Client, *proto.Error) {
	t.Helper()
	return dial(t, url, seed, join, false)
}

// DialCourier connects as a courier (non-member DM deliverer).
func DialCourier(t testing.TB, url string, seed []byte) (*Client, *proto.Error) {
	t.Helper()
	return dial(t, url, seed, nil, true)
}

func dial(t testing.TB, url string, seed []byte, join *proto.Join, courier bool) (*Client, *proto.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	url = strings.Replace(strings.Replace(url, "http://", "ws://", 1), "https://", "wss://", 1)
	conn, _, err := websocket.Dial(ctx, url+"/ws", nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.SetReadLimit(1 << 20)
	c := &Client{t: t, Conn: conn, Key: ed25519.NewKeyFromSeed(seed), frames: make(chan proto.Frame, 512), Closed: make(chan websocket.StatusCode, 1)}
	nonce := make([]byte, 32)
	rand.Read(nonce)
	c.write(ctx, proto.Frame{T: "hello"}, proto.Hello{V: 1, Nonce: nonce})
	f := c.read(ctx)
	if f.T != "server_hello" {
		t.Fatalf("expected server_hello, got %s", f.T)
	}
	json.Unmarshal(f.D, &c.Hello)
	if !ed25519.Verify(ed25519.PublicKey(c.Hello.ServerPub), proto.ServerAuthMessage(nonce, c.Hello.Nonce), c.Hello.Sig) {
		t.Fatal("server signature invalid")
	}
	if join != nil && join.PowNonce == nil {
		join.PowNonce = SolvePow(c.Hello.PowChallenge, c.Key.Public().(ed25519.PublicKey), c.Hello.PowBits)
	}
	pub := c.Key.Public().(ed25519.PublicKey)
	c.write(ctx, proto.Frame{T: "auth"}, proto.Auth{AccountPub: proto.B64(pub),
		Sig: ed25519.Sign(c.Key, proto.ClientAuthMessage(c.Hello.Nonce, nonce, c.Hello.ServerPub)), Join: join, Courier: courier})
	f = c.read(ctx)
	if f.T == "error" {
		var e proto.Error
		json.Unmarshal(f.D, &e)
		conn.CloseNow()
		return nil, &e
	}
	if f.T != "welcome" {
		t.Fatalf("expected welcome, got %s", f.T)
	}
	c.Welcome = f.D
	go c.loop()
	return c, nil
}

func SolvePow(challenge, pub []byte, bits int) []byte {
	n := make([]byte, 16)
	for i := uint64(0); ; i++ {
		binary.BigEndian.PutUint64(n[8:], i)
		if proto.PowValid(challenge, pub, n, bits) {
			return n
		}
	}
}

func (c *Client) write(ctx context.Context, f proto.Frame, d any) {
	b, _ := json.Marshal(d)
	f.D = b
	out, _ := json.Marshal(f)
	if err := c.Conn.Write(ctx, websocket.MessageText, out); err != nil {
		c.t.Fatalf("write: %v", err)
	}
}

func (c *Client) read(ctx context.Context) proto.Frame {
	_, b, err := c.Conn.Read(ctx)
	if err != nil {
		c.t.Fatalf("read: %v", err)
	}
	var f proto.Frame
	json.Unmarshal(b, &f)
	return f
}

func (c *Client) loop() {
	for {
		_, b, err := c.Conn.Read(context.Background())
		if err != nil {
			c.Closed <- websocket.CloseStatus(err)
			close(c.frames)
			return
		}
		var f proto.Frame
		json.Unmarshal(b, &f)
		c.frames <- f
	}
}

// Request sends t/d and waits for the reply with the same id (or an error frame for it).
func (c *Client) Request(t string, d any) (json.RawMessage, *proto.Error) {
	c.t.Helper()
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.write(ctx, proto.Frame{T: t, ID: id}, d)
	for {
		select {
		case f, ok := <-c.frames:
			if !ok {
				return nil, &proto.Error{Code: "closed"}
			}
			if f.ID != id {
				if f.ID == 0 {
					c.mu.Lock()
					c.pending = append(c.pending, f)
					c.mu.Unlock()
				}
				continue
			}
			if f.T == "error" {
				var e proto.Error
				json.Unmarshal(f.D, &e)
				return nil, &e
			}
			return f.D, nil
		case <-ctx.Done():
			c.t.Fatalf("timeout waiting for reply to %s", t)
		}
	}
}

// WriteRaw sends raw bytes (for malformed-frame tests).
func (c *Client) WriteRaw(b []byte) error {
	return c.Conn.Write(context.Background(), websocket.MessageText, b)
}

// Next waits for a pushed frame of type t (skipping others).
func (c *Client) Next(t string, timeout time.Duration) (json.RawMessage, bool) {
	c.mu.Lock()
	for i, f := range c.pending {
		if f.T == t {
			c.pending = append(c.pending[:i], c.pending[i+1:]...)
			c.mu.Unlock()
			return f.D, true
		}
	}
	c.mu.Unlock()
	deadline := time.After(timeout)
	for {
		select {
		case f, ok := <-c.frames:
			if !ok {
				return nil, false
			}
			if f.T == t && f.ID == 0 {
				return f.D, true
			}
			if f.ID == 0 {
				c.mu.Lock()
				c.pending = append(c.pending, f)
				c.mu.Unlock()
			}
		case <-deadline:
			return nil, false
		}
	}
}

func (c *Client) Pub() ed25519.PublicKey { return c.Key.Public().(ed25519.PublicKey) }
func (c *Client) Close()                 { c.Conn.Close(websocket.StatusNormalClosure, "") }

// DialBadSig performs a handshake whose client signature covers the wrong bytes.
func DialBadSig(t testing.TB, url string) *proto.Error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url = strings.Replace(url, "http://", "ws://", 1)
	conn, _, err := websocket.Dial(ctx, url+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &Client{t: t, Conn: conn, Key: ed25519.NewKeyFromSeed(Seed(99))}
	nonce := make([]byte, 32)
	c.write(ctx, proto.Frame{T: "hello"}, proto.Hello{V: 1, Nonce: nonce})
	json.Unmarshal(c.read(ctx).D, &c.Hello)
	c.write(ctx, proto.Frame{T: "auth"}, proto.Auth{AccountPub: proto.B64(c.Pub()), Sig: ed25519.Sign(c.Key, []byte("wrong"))})
	var e proto.Error
	json.Unmarshal(c.read(ctx).D, &e)
	return &e
}

// DrainPushes returns every pushed frame received so far (waiting up to d for more) and clears them.
func (c *Client) DrainPushes(d time.Duration) []json.RawMessage {
	deadline := time.After(d)
	for done := false; !done; {
		select {
		case f, ok := <-c.frames:
			if !ok {
				done = true
			} else if f.ID == 0 {
				c.mu.Lock()
				c.pending = append(c.pending, f)
				c.mu.Unlock()
			}
		case <-deadline:
			done = true
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]json.RawMessage, 0, len(c.pending))
	for _, f := range c.pending {
		out = append(out, f.D)
	}
	c.pending = nil
	return out
}
