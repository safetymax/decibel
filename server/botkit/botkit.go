// Package botkit is the Go library for Decibel bots (public API: import "decibel/botkit"; voice in
// "decibel/botkit/voice"). It is what the built-in music bot and the test bot use. A bot is an ordinary member: its own
// Ed25519 key, joined by invite, same protocol and permissions as people. It shows a "Bot" tag
// because its profile says so. The server is pinned by fingerprint (from the invite) on every connect.
package botkit

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"decibel/internal/ident"
	"decibel/internal/profile"
	"decibel/internal/proto"

	"github.com/coder/websocket"
)

// Invite is what a decibel:// invite link carries.
type Invite struct{ Host, FP, Code string }

// ParseInvite reads decibel://host:port/?fp=...&i=... links.
func ParseInvite(link string) (Invite, error) {
	u, err := url.Parse(strings.Replace(strings.TrimSpace(link), "decibel://", "x-decibel://", 1))
	if err != nil || u.Host == "" {
		return Invite{}, errors.New("not a decibel:// invite link")
	}
	host := u.Host
	if u.Port() == "" {
		host += ":7700"
	}
	fp := strings.ToUpper(u.Query().Get("fp"))
	if len(fp) != 32 {
		return Invite{}, errors.New("invite has no server fingerprint")
	}
	return Invite{Host: host, FP: fp, Code: u.Query().Get("i")}, nil
}

type Client struct {
	Host string
	FP   string
	Key  ed25519.PrivateKey
	// InsecureTLS skips certificate checks (self-signed servers). The server is still verified by its
	// signed handshake against the pinned fingerprint.
	InsecureTLS bool
	// OnEvent receives every push frame (msg.new, members.update, ...). Called from the read loop.
	OnEvent func(t string, d json.RawMessage)
	// Dial, when set, opens the connection (e.g. an in-memory pipe for a bot inside the server).
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Plain connects with ws:// instead of wss:// (a --dev server on loopback, or a bot inside the server).
	Plain bool
	// OnWelcome runs after every (re)connect with the welcome payload.
	OnWelcome func(w json.RawMessage)

	mu        sync.Mutex
	conn      *websocket.Conn
	nextID    int64
	waiting   map[int64]chan proto.Frame
	welcome   json.RawMessage
	subs      map[string]map[int]func(json.RawMessage)
	subN      int
	connected bool
	joined    bool
}

func (c *Client) Token() string { return ident.AccountToken(c.Key.Public().(ed25519.PublicKey)) }

// Run connects (joining with `join` the first time if given) and reconnects with backoff until ctx ends.
func (c *Client) Run(ctx context.Context, join *proto.Join) error {
	backoff := time.Second
	for ctx.Err() == nil {
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		err := c.session(ctx, join)
		c.mu.Lock()
		got := c.connected
		c.mu.Unlock()
		if got {
			backoff = time.Second // it worked for a while: the next drop retries quickly again
		}
		var pe *proto.Error
		if errors.As(err, &pe) && pe.Code != "rate_limited" {
			return err // auth refused: retrying won't help
		}
		if got || c.joined {
			c.joined = true
			join = nil // joined once: later connects are plain logins
		}
		log.Printf("botkit: disconnected (%v), retrying in %s", err, backoff)
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, time.Minute)
	}
	return ctx.Err()
}

func (c *Client) session(ctx context.Context, join *proto.Join) error {
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	opts := &websocket.DialOptions{}
	if c.InsecureTLS || c.Dial != nil {
		opts.HTTPClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: c.InsecureTLS}, DialContext: c.Dial}}
	}
	scheme := "wss://"
	if c.Plain {
		scheme = "ws://"
	}
	conn, _, err := websocket.Dial(dctx, scheme+c.Host+"/ws", opts)
	if err != nil {
		return err
	}
	conn.SetReadLimit(4 << 20)
	defer conn.CloseNow()
	nonce := make([]byte, 32)
	rand.Read(nonce)
	if err := write(dctx, conn, proto.Frame{T: "hello"}, proto.Hello{V: 1, Nonce: nonce}); err != nil {
		return err
	}
	f, err := read(dctx, conn)
	if err != nil {
		return err
	}
	var hello proto.ServerHello
	json.Unmarshal(f.D, &hello)
	if f.T != "server_hello" || !ed25519.Verify(ed25519.PublicKey(hello.ServerPub), proto.ServerAuthMessage(nonce, hello.Nonce), hello.Sig) {
		return errors.New("server handshake invalid")
	}
	if got := ident.Fingerprint(ed25519.PublicKey(hello.ServerPub)); got != c.FP {
		return &proto.Error{Code: "fp_mismatch", Msg: fmt.Sprintf("server key changed: %s (pinned %s)", got, c.FP)}
	}
	pub := c.Key.Public().(ed25519.PublicKey)
	if join != nil && join.PowNonce == nil {
		join.PowNonce = SolvePow(hello.PowChallenge, pub, hello.PowBits)
	}
	auth := proto.Auth{AccountPub: proto.B64(pub), Sig: ed25519.Sign(c.Key, proto.ClientAuthMessage(hello.Nonce, nonce, hello.ServerPub)), Join: join}
	if err := write(dctx, conn, proto.Frame{T: "auth"}, auth); err != nil {
		return err
	}
	if f, err = read(dctx, conn); err != nil {
		return err
	}
	if f.T == "error" {
		var e proto.Error
		json.Unmarshal(f.D, &e)
		return &e
	}
	c.mu.Lock()
	c.conn, c.welcome, c.waiting, c.connected = conn, f.D, map[int64]chan proto.Frame{}, true
	c.mu.Unlock()
	if c.OnWelcome != nil {
		go c.OnWelcome(f.D)
	}
	for {
		f, err := read(ctx, conn)
		if err != nil {
			c.mu.Lock()
			c.conn = nil
			for _, ch := range c.waiting {
				close(ch)
			}
			c.waiting = nil
			c.mu.Unlock()
			return err
		}
		if f.ID != 0 {
			c.mu.Lock()
			ch := c.waiting[f.ID]
			delete(c.waiting, f.ID)
			c.mu.Unlock()
			if ch != nil {
				ch <- f
			}
			continue
		}
		c.mu.Lock()
		var fns []func(json.RawMessage)
		for _, fn := range c.subs[f.T] {
			fns = append(fns, fn)
		}
		c.mu.Unlock()
		for _, fn := range fns {
			fn(f.D)
		}
		if c.OnEvent != nil {
			c.OnEvent(f.T, f.D)
		}
	}
}

// On subscribes to one kind of push event (called from the read loop, keep it short); off unsubscribes.
// Next to OnEvent, so packages like botkit/voice can listen without taking it over.
func (c *Client) On(t string, fn func(d json.RawMessage)) (off func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.subs == nil {
		c.subs = map[string]map[int]func(json.RawMessage){}
	}
	if c.subs[t] == nil {
		c.subs[t] = map[int]func(json.RawMessage){}
	}
	c.subN++
	id := c.subN
	c.subs[t][id] = fn
	return func() { c.mu.Lock(); delete(c.subs[t], id); c.mu.Unlock() }
}

// Welcome returns the latest welcome payload (nil before the first connect).
func (c *Client) Welcome() json.RawMessage { c.mu.Lock(); defer c.mu.Unlock(); return c.welcome }

// Connected reports whether the bot is connected right now.
func (c *Client) Connected() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.conn != nil }

// Request sends one call and waits for its answer (or an error frame).
func (c *Client) Request(ctx context.Context, t string, d any) (json.RawMessage, error) {
	c.mu.Lock()
	conn := c.conn
	if conn == nil {
		c.mu.Unlock()
		return nil, errors.New("not connected")
	}
	c.nextID++
	id := c.nextID
	ch := make(chan proto.Frame, 1)
	c.waiting[id] = ch
	c.mu.Unlock()
	if err := write(ctx, conn, proto.Frame{T: t, ID: id}, d); err != nil {
		return nil, err
	}
	select {
	case f, ok := <-ch:
		if !ok {
			return nil, errors.New("disconnected")
		}
		if f.T == "error" {
			var e proto.Error
			json.Unmarshal(f.D, &e)
			return nil, &e
		}
		return f.D, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SetProfile signs and publishes a profile for this server (bot = true shows the Bot tag).
func (c *Client) SetProfile(ctx context.Context, p profile.Profile) error {
	p.V, p.ServerFP, p.UpdatedAt = 1, c.FP, time.Now().UnixMilli()
	doc, _ := json.Marshal(p)
	sig := ed25519.Sign(c.Key, append([]byte(profile.SigContext), doc...))
	_, err := c.Request(ctx, "profile.set", map[string]any{"doc": string(doc), "sig": proto.B64(sig)})
	return err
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

func write(ctx context.Context, conn *websocket.Conn, f proto.Frame, d any) error {
	b, _ := json.Marshal(d)
	f.D = b
	out, _ := json.Marshal(f)
	return conn.Write(ctx, websocket.MessageText, out)
}

func read(ctx context.Context, conn *websocket.Conn) (proto.Frame, error) {
	_, b, err := conn.Read(ctx)
	var f proto.Frame
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	return f, err
}
