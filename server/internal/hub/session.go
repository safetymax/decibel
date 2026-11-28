package hub

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"decibel/internal/proto"

	"github.com/coder/websocket"
)

// Session is one authenticated connection. Handlers for a session run one at a time.
type Session struct {
	hub       *Hub
	conn      *websocket.Conn
	key       ed25519.PublicKey
	token     string
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
	welcome   any
	courier   bool
	started   time.Time

	logMu sync.Mutex
	log   []string // last frame types, for the debug page

	// Data is free for the server to attach per-session state (e.g. persona info).
	Data sync.Map

	tokens float64 // request token bucket (only touched by the reader goroutine)
	last   time.Time
}

var reqBurst, reqPerSec = 30.0, 15.0

// SetRequestRate changes every session's request budget (tests that sweep all request types).
func SetRequestRate(burst, perSec float64) { reqBurst, reqPerSec = burst, perSec }

// allow is a per-session token bucket for all requests (DoS guard on every handler).
func (s *Session) allow() (bool, int64) {
	now := time.Now()
	if s.last.IsZero() {
		s.tokens, s.last = reqBurst, now
	}
	s.tokens = min(reqBurst, s.tokens+now.Sub(s.last).Seconds()*reqPerSec)
	s.last = now
	if s.tokens >= 1 {
		s.tokens--
		return true, 0
	}
	return false, int64((1 - s.tokens) / reqPerSec * 1000)
}

func (s *Session) Key() ed25519.PublicKey { return s.key }
func (s *Session) Token() string          { return s.token }
func (s *Session) Courier() bool          { return s.courier }

// Send pushes a frame to this session.
func (s *Session) Send(t string, d any) { s.enqueue(encode(t, 0, d)) }

// Close ends the session with a close code.
func (s *Session) Close(code websocket.StatusCode, reason string) {
	s.conn.Close(code, reason)
}

// RecentFrames returns the last frame types seen (debug).
func (s *Session) RecentFrames() []string {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	return append([]string(nil), s.log...)
}

func (s *Session) note(dir, t string) {
	s.logMu.Lock()
	s.log = append(s.log, dir+" "+t)
	if len(s.log) > 200 {
		s.log = s.log[len(s.log)-200:]
	}
	s.logMu.Unlock()
}

func (s *Session) enqueue(b []byte) {
	select {
	case s.send <- b:
	case <-s.done:
	default:
		go s.conn.Close(CloseSlow, "too slow")
	}
}

func (s *Session) writer() {
	for {
		select {
		case b := <-s.send:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := s.conn.Write(ctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				s.conn.CloseNow()
				return
			}
		case <-s.done:
			return
		}
	}
}

func (s *Session) writeNow(ctx context.Context, t string, id int64, d any) error {
	return s.conn.Write(ctx, websocket.MessageText, encode(t, id, d))
}

func (s *Session) readTyped(ctx context.Context, t string, v any) error {
	_, b, err := s.conn.Read(ctx)
	if err != nil {
		return err
	}
	var f proto.Frame
	if err := json.Unmarshal(b, &f); err != nil || f.T != t {
		return errors.New("unexpected frame")
	}
	return json.Unmarshal(f.D, v)
}

func (s *Session) reader(ctx context.Context) {
	for {
		_, b, err := s.conn.Read(ctx)
		if err != nil {
			return
		}
		var f proto.Frame
		if err := json.Unmarshal(b, &f); err != nil || f.T == "" {
			s.conn.Close(CloseBadFrame, "malformed frame")
			return
		}
		s.note("in", f.T)
		s.dispatch(f)
	}
}

func (s *Session) dispatch(f proto.Frame) {
	if ok, retry := s.allow(); !ok {
		s.enqueue(encode("error", f.ID, &proto.Error{Code: "rate_limited", Msg: "too many requests", RetryMs: retry}))
		return
	}
	fn, ok := s.hub.handlers[f.T]
	if ok && s.courier && !s.hub.courier[f.T] {
		s.enqueue(encode("error", f.ID, proto.Err("forbidden", "couriers can only deliver messages")))
		return
	}
	if !ok {
		s.enqueue(encode("error", f.ID, proto.Err("unknown_type", f.T)))
		return
	}
	res, err := safeCall(fn, s, f.D)
	if err != nil {
		var pe *proto.Error
		if !errors.As(err, &pe) {
			log.Printf("handler %s: %v", f.T, err)
			pe = proto.Err("internal", "server error")
		}
		s.enqueue(encode("error", f.ID, pe))
		return
	}
	if res == nil {
		res = struct{}{}
	}
	s.enqueue(encode(f.T, f.ID, res))
}

func safeCall(fn HandlerFunc, s *Session, d json.RawMessage) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn(s, d)
}
