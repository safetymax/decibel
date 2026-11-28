package builtinbot

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
)

// pipeListener hands in-memory connections to an http.Server, so the built-in bot talks to its own server
// without the network (same protocol and checks as any bot; works with every TLS mode and listen address).
type pipeListener struct {
	conns chan net.Conn
	once  sync.Once
	done  chan struct{}
}

func NewPipe() *pipeListener {
	return &pipeListener{conns: make(chan net.Conn), done: make(chan struct{})}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error { l.once.Do(func() { close(l.done) }); return nil }

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

// Dial is a botkit.Client.Dial that connects to the listener.
func (l *pipeListener) Dial(ctx context.Context, _, _ string) (net.Conn, error) {
	a, b := net.Pipe()
	select {
	case l.conns <- b:
		return a, nil
	case <-l.done:
		return nil, errors.New("server stopped")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "127.0.0.1:0" }

// serve runs h on the listener until ctx ends.
func Serve(ctx context.Context, l *pipeListener, h http.Handler) {
	srv := &http.Server{Handler: h}
	go func() { <-ctx.Done(); srv.Close(); l.Close() }()
	srv.Serve(l)
}
