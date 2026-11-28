package musicbot

import (
	"context"
	"testing"
	"time"

	"decibel/botkit/voice"
)

// A song that stops sending audio is given up (so the queue moves on); a paused one isn't.
func TestStallWatch(t *testing.T) {
	StallAfter = 300 * time.Millisecond
	defer func() { StallAfter = 20 * time.Second }()
	b := &Bot{}
	vc := &voice.Conn{}
	ctx, cancel := context.WithCancel(context.Background())
	stalled := b.watchStall(ctx, cancel, vc, Track{ID: "x"})
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("a silent song wasn't given up")
	}
	if !stalled.Load() {
		t.Fatal("not marked as stalled")
	}
	// paused: never given up
	b.q.Paused = true
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	stalled2 := b.watchStall(ctx2, cancel2, vc, Track{ID: "y"})
	time.Sleep(time.Second)
	if stalled2.Load() || ctx2.Err() != nil {
		t.Fatal("a paused song was given up")
	}
}
