// Package hub runs WebSocket sessions: the authenticated handshake, request
// routing to registered handlers, and broadcasts to permitted sessions.
package hub

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"decibel/internal/proto"

	"github.com/coder/websocket"
)

// Close codes sent to clients.
const (
	CloseAuth     websocket.StatusCode = 4001
	CloseKicked   websocket.StatusCode = 4003
	CloseSlow     websocket.StatusCode = 4008
	CloseBadFrame websocket.StatusCode = 4400
	CloseTooMany  websocket.StatusCode = 4029 // the account has too many connections: the oldest goes
)

// MaxSessionsPerKey: connections one account may hold (devices, windows). The oldest is closed when
// a new one arrives. MaxCouriers: DM deliverers from other servers, all together.
var MaxSessionsPerKey, MaxCouriers = 10, 256

// Policy is implemented by the server (guard/chat) and decides membership and visibility.
type Policy interface {
	// Admit runs after the client's signature verified; join is nil for returning members.
	Admit(s *Session, join *proto.Join, powChallenge []byte) error
	// Welcome returns the initial state merged into the welcome frame.
	Welcome(s *Session) any
	// CanView reports whether key may see events of channelID.
	CanView(key ed25519.PublicKey, channelID int64) bool
	// Closed is called after a session ends.
	Closed(s *Session)
	// Presence is called when key's first session opens (online) or its last one closes (offline).
	// Calls are serialized and happen in the same order as the session changes.
	Presence(key ed25519.PublicKey, online bool)
	// AdmitCourier decides whether a non-member may connect to deliver DM envelopes.
	AdmitCourier(s *Session) error
}

type HandlerFunc func(s *Session, d json.RawMessage) (any, error)

type Hub struct {
	key      ed25519.PrivateKey
	name     string
	powBits  int
	policy   Policy
	handlers map[string]HandlerFunc
	courier  map[string]bool // handlers couriers may call

	presMu   sync.Mutex // serializes presence transitions + their callbacks
	mu       sync.RWMutex
	sessions map[*Session]struct{}
	byToken  map[string]*Session
	couriers map[*Session]struct{}

	pendMu   sync.Mutex
	pending  map[string]int // handshakes in progress per IP
	pendings int
}

// Connections that haven't finished the handshake are capped (per IP and in total), so nobody can
// tie up the server by opening many sockets and never saying hello. Loopback is exempt unless
// ExemptLoopback is false (a reverse proxy on this machine would look like one IP; tests turn it off).
var (
	MaxPendingPerIP = 16
	MaxPendingTotal = 512
	ExemptLoopback  = true
	HelloTimeout    = 15 * time.Second
)

func (h *Hub) pendingAdd(ip string) bool {
	h.pendMu.Lock()
	defer h.pendMu.Unlock()
	if h.pending == nil {
		h.pending = map[string]int{}
	}
	loop := ExemptLoopback && net.ParseIP(ip) != nil && net.ParseIP(ip).IsLoopback()
	if h.pendings >= MaxPendingTotal || (!loop && h.pending[ip] >= MaxPendingPerIP) {
		return false
	}
	h.pending[ip]++
	h.pendings++
	return true
}

func (h *Hub) pendingDone(ip string) {
	h.pendMu.Lock()
	defer h.pendMu.Unlock()
	if h.pending[ip]--; h.pending[ip] <= 0 {
		delete(h.pending, ip)
	}
	h.pendings--
}

func New(key ed25519.PrivateKey, name string, powBits int, policy Policy) *Hub {
	return &Hub{key: key, name: name, powBits: powBits, policy: policy, handlers: map[string]HandlerFunc{}, courier: map[string]bool{},
		sessions: map[*Session]struct{}{}, byToken: map[string]*Session{}, couriers: map[*Session]struct{}{}}
}

func (h *Hub) SetPowBits(n int)                  { h.mu.Lock(); h.powBits = n; h.mu.Unlock() }
func (h *Hub) SetName(n string)                  { h.mu.Lock(); h.name = n; h.mu.Unlock() }
func (h *Hub) Register(t string, fn HandlerFunc) { h.handlers[t] = fn }

// Methods lists every registered request type (tests: security sweeps call each one).
func (h *Hub) Methods() []string {
	out := make([]string, 0, len(h.handlers))
	for k := range h.handlers {
		out = append(out, k)
	}
	return out
}

// RegisterCourier registers a handler that couriers (non-member DM deliverers) may call too.
func (h *Hub) RegisterCourier(t string, fn HandlerFunc) { h.handlers[t] = fn; h.courier[t] = true }

// Couriers returns how many courier connections are open (debug).
func (h *Hub) Couriers() int                { h.mu.RLock(); defer h.mu.RUnlock(); return len(h.couriers) }
func (h *Hub) PublicKey() ed25519.PublicKey { return h.key.Public().(ed25519.PublicKey) }

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.ServeWS(w, r) }

// ServeWS upgrades the request and runs the session until it ends.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if !h.pendingAdd(ip) {
		http.Error(w, "too many connections at once, try again shortly", http.StatusTooManyRequests)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // origin-agnostic: clients connect cross-origin by design; auth is the signed handshake
	if err != nil {
		h.pendingDone(ip)
		return
	}
	conn.SetReadLimit(proto.MaxFrameBytes)
	s := &Session{hub: h, conn: conn, send: make(chan []byte, 256), done: make(chan struct{})}
	ctx := r.Context()
	err = h.handshake(ctx, s)
	h.pendingDone(ip)
	if err != nil {
		return
	}
	s.Send("welcome", s.welcome) // queued first: nothing (e.g. our own presence) may arrive before it
	s.welcome = nil
	h.add(s)
	defer h.remove(s)
	go s.writer()
	s.reader(ctx)
}

func (h *Hub) handshake(ctx context.Context, s *Session) error {
	hctx, cancel := context.WithTimeout(ctx, 90*time.Second) // includes the client solving the join proof-of-work
	defer cancel()
	var hello proto.Hello
	helloCtx, cancelHello := context.WithTimeout(hctx, HelloTimeout)
	err := s.readTyped(helloCtx, "hello", &hello)
	cancelHello()
	if err != nil || len(hello.Nonce) != 32 {
		s.conn.Close(CloseBadFrame, "expected hello")
		return errors.New("bad hello")
	}
	sn, ch := make([]byte, 32), make([]byte, 32)
	rand.Read(sn)
	rand.Read(ch)
	h.mu.RLock()
	sh := proto.ServerHello{V: proto.Version, ServerPub: proto.B64(h.PublicKey()), Nonce: sn,
		Sig: ed25519.Sign(h.key, proto.ServerAuthMessage(hello.Nonce, sn)), PowChallenge: ch, PowBits: h.powBits, Name: h.name}
	h.mu.RUnlock()
	if err := s.writeNow(hctx, "server_hello", 0, sh); err != nil {
		return err
	}
	var auth proto.Auth
	if err := s.readTyped(hctx, "auth", &auth); err != nil || len(auth.AccountPub) != ed25519.PublicKeySize {
		s.conn.Close(CloseBadFrame, "expected auth")
		return errors.New("bad auth")
	}
	fail := func(e *proto.Error) error {
		s.writeNow(hctx, "error", 0, e)
		s.conn.Close(CloseAuth, e.Code)
		return e
	}
	if !ed25519.Verify(ed25519.PublicKey(auth.AccountPub), proto.ClientAuthMessage(sn, hello.Nonce, h.PublicKey()), auth.Sig) {
		return fail(proto.Err("bad_sig", "signature did not verify"))
	}
	s.key = ed25519.PublicKey(auth.AccountPub)
	if auth.Courier {
		s.courier = true
		if err := h.policy.AdmitCourier(s); err != nil {
			var pe *proto.Error
			if !errors.As(err, &pe) {
				pe = proto.Err("internal", "server error")
			}
			return fail(pe)
		}
		s.welcome = map[string]any{"courier": true}
		return nil
	}
	if err := h.policy.Admit(s, auth.Join, ch); err != nil {
		var pe *proto.Error
		if !errors.As(err, &pe) {
			log.Printf("admit: %v", err)
			pe = proto.Err("internal", "server error")
		}
		return fail(pe)
	}
	tok := make([]byte, 32)
	rand.Read(tok)
	s.token = base64.RawURLEncoding.EncodeToString(tok)
	welcome := map[string]any{}
	if b, err := json.Marshal(h.policy.Welcome(s)); err == nil {
		json.Unmarshal(b, &welcome)
	}
	welcome["session_token"] = s.token
	s.welcome = welcome
	return nil
}

func (h *Hub) add(s *Session) {
	s.started = time.Now()
	if s.courier {
		h.mu.Lock()
		full := len(h.couriers) >= MaxCouriers
		if !full {
			h.couriers[s] = struct{}{}
		}
		h.mu.Unlock()
		if full {
			s.conn.Close(CloseTooMany, "too many deliveries at once")
		}
		return
	}
	h.presMu.Lock() // always before h.mu
	defer h.presMu.Unlock()
	h.mu.Lock()
	n := h.countLocked(s.key)
	if n >= MaxSessionsPerKey {
		var oldest *Session
		for o := range h.sessions {
			if bytes.Equal(o.key, s.key) && (oldest == nil || o.started.Before(oldest.started)) {
				oldest = o
			}
		}
		if oldest != nil {
			go oldest.conn.Close(CloseTooMany, "this account opened too many connections; this one was the oldest")
		}
	}
	first := n == 0
	h.sessions[s] = struct{}{}
	h.byToken[s.token] = s
	h.mu.Unlock()
	if first {
		h.policy.Presence(s.key, true)
	}
}

// countLocked counts key's member sessions; h.mu must be held.
func (h *Hub) countLocked(key ed25519.PublicKey) int {
	n := 0
	for o := range h.sessions {
		if bytes.Equal(o.key, key) {
			n++
		}
	}
	return n
}

func (h *Hub) remove(s *Session) {
	if s.courier {
		h.mu.Lock()
		delete(h.couriers, s)
		h.mu.Unlock()
		s.closeOnce.Do(func() { close(s.done) })
		return
	}
	h.presMu.Lock()
	h.mu.Lock()
	delete(h.sessions, s)
	delete(h.byToken, s.token)
	last := h.countLocked(s.key) == 0
	h.mu.Unlock()
	if last {
		h.policy.Presence(s.key, false)
	}
	h.presMu.Unlock()
	s.closeOnce.Do(func() { close(s.done) })
	h.policy.Closed(s)
}

// SessionByToken resolves an upload bearer token.
func (h *Hub) SessionByToken(tok string) *Session {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.byToken[tok]
}

// Sessions returns a snapshot of connected sessions.
func (h *Hub) Sessions() []*Session {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*Session, 0, len(h.sessions))
	for s := range h.sessions {
		out = append(out, s)
	}
	return out
}

// SessionsFor returns all sessions authenticated as key.
func (h *Hub) SessionsFor(key ed25519.PublicKey) []*Session {
	var out []*Session
	for _, s := range h.Sessions() {
		if bytes.Equal(s.key, key) {
			out = append(out, s)
		}
	}
	return out
}

// Broadcast sends to every session that may view channelID.
func (h *Hub) Broadcast(channelID int64, t string, d any) {
	b := encode(t, 0, d)
	for _, s := range h.Sessions() {
		if h.policy.CanView(s.key, channelID) {
			s.enqueue(b)
		}
	}
}

// BroadcastAll sends to every session.
func (h *Hub) BroadcastAll(t string, d any) {
	b := encode(t, 0, d)
	for _, s := range h.Sessions() {
		s.enqueue(b)
	}
}

func encode(t string, id int64, d any) []byte {
	raw, err := json.Marshal(d)
	if err != nil {
		raw = []byte("null")
	}
	b, _ := json.Marshal(proto.Frame{T: t, ID: id, D: raw})
	return b
}
