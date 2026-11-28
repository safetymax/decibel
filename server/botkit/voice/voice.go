// Package voice lets a bot join a Decibel voice channel and send audio (Opus packets), e.g. a music bot.
// It speaks the same signaling as the apps: voice.join gives the server's offer, the bot answers with
// voice.answer and answers later renegotiations ('voice.offer' events). The bot joins deafened: it only
// sends. Audio goes out as Opus packets; Play paces a packet source (like WebM from yt-dlp) in real time.
package voice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"decibel/botkit"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// Signaler carries the voice signaling (botkit: voice.join / voice.answer / voice.leave; tests: the relay).
type Signaler interface {
	Join(ctx context.Context, channel int64) (offer string, err error)
	Answer(ctx context.Context, sdp string) error
	Leave(ctx context.Context)
}

type botSignaler struct{ c *botkit.Client }

func (b botSignaler) Join(ctx context.Context, channel int64) (string, error) {
	r, err := b.c.Request(ctx, "voice.join", map[string]any{"channel_id": channel, "deafened": true})
	if err != nil {
		return "", err
	}
	var j struct {
		SDP string `json:"sdp"`
	}
	json.Unmarshal(r, &j)
	return j.SDP, nil
}
func (b botSignaler) Answer(ctx context.Context, sdp string) error {
	_, err := b.c.Request(ctx, "voice.answer", map[string]any{"sdp": sdp})
	return err
}
func (b botSignaler) Leave(ctx context.Context) { b.c.Request(ctx, "voice.leave", nil) }

// Conn is a bot's voice connection to one channel.
type Conn struct {
	Channel int64
	sig     Signaler
	pc      *webrtc.PeerConnection
	track   *webrtc.TrackLocalStaticSample
	mu      sync.Mutex // signaling
	offs    []func()
	closed  atomic.Bool
	ended   chan string
	// Sent counts the Opus packets written (debug + tests).
	Sent atomic.Int64
}

// Source gives Opus packets one by one (io.EOF at the end); *WebM is one.
type Source interface{ Next() ([]byte, error) }

// Join enters a voice channel through a botkit client (deafened: the bot only sends).
func Join(ctx context.Context, c *botkit.Client, channel int64) (*Conn, error) {
	v, err := newConn(botSignaler{c}, channel)
	if err != nil {
		return nil, err
	}
	v.offs = append(v.offs,
		c.On("voice.offer", func(d json.RawMessage) {
			var o struct {
				ChannelID int64  `json:"channel_id"`
				SDP       string `json:"sdp"`
			}
			if json.Unmarshal(d, &o) == nil && o.ChannelID == channel {
				go v.Renegotiate(o.SDP)
			}
		}),
		c.On("voice.ended", func(d json.RawMessage) {
			var e struct {
				ChannelID int64  `json:"channel_id"`
				Reason    string `json:"reason"`
			}
			if json.Unmarshal(d, &e) == nil && e.ChannelID == channel {
				select {
				case v.ended <- e.Reason:
				default:
				}
			}
		}),
	)
	if err := v.start(ctx); err != nil {
		return nil, err
	}
	return v, nil
}

// JoinWith enters a voice channel with another signaling path (tests). Renegotiation offers go to Renegotiate.
func JoinWith(ctx context.Context, sig Signaler, channel int64) (*Conn, error) {
	v, err := newConn(sig, channel)
	if err != nil {
		return nil, err
	}
	if err := v.start(ctx); err != nil {
		return nil, err
	}
	return v, nil
}

func newConn(sig Signaler, channel int64) (*Conn, error) {
	me := &webrtc.MediaEngine{}
	if err := me.RegisterDefaultCodecs(); err != nil {
		return nil, err
	}
	api := webrtc.NewAPI(webrtc.WithMediaEngine(me))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "audio", "bot")
	if err != nil {
		pc.Close()
		return nil, err
	}
	v := &Conn{Channel: channel, sig: sig, pc: pc, track: track, ended: make(chan string, 1)}
	pc.OnTrack(func(t *webrtc.TrackRemote, _ *webrtc.RTPReceiver) { // others' voices: not listened to
		b := make([]byte, 1500)
		for {
			if _, _, err := t.Read(b); err != nil {
				return
			}
		}
	})
	return v, nil
}

func (v *Conn) start(ctx context.Context) error {
	offer, err := v.sig.Join(ctx, v.Channel)
	if err != nil {
		v.close()
		return err
	}
	if err := v.answer(ctx, offer, true); err != nil {
		v.sig.Leave(context.Background())
		v.close()
		return err
	}
	return nil
}

// Renegotiate answers a later offer from the server (someone joined or left).
func (v *Conn) Renegotiate(offer string) {
	if err := v.answer(context.Background(), offer, false); err != nil {
		log.Printf("botkit/voice: renegotiation: %v", err)
	}
}

func (v *Conn) answer(ctx context.Context, offer string, first bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closed.Load() {
		return errors.New("closed")
	}
	if err := v.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return err
	}
	if first {
		s, err := v.pc.AddTrack(v.track)
		if err != nil {
			return err
		}
		go func() { // drain RTCP so the sender keeps working
			b := make([]byte, 1500)
			for {
				if _, _, err := s.Read(b); err != nil {
					return
				}
			}
		}()
	}
	ans, err := v.pc.CreateAnswer(nil)
	if err != nil {
		return err
	}
	done := webrtc.GatheringCompletePromise(v.pc)
	if err := v.pc.SetLocalDescription(ans); err != nil {
		return err
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	return v.sig.Answer(ctx, v.pc.LocalDescription().SDP)
}

// Ended receives the reason when the server ends the bot's voice (kicked, moved, ...).
func (v *Conn) Ended() <-chan string { return v.ended }

// Write sends one Opus packet that holds d of audio (not paced: Play paces).
func (v *Conn) Write(p []byte, d time.Duration) error {
	if v.closed.Load() {
		return errors.New("closed")
	}
	v.Sent.Add(1)
	return v.track.WriteSample(media.Sample{Data: p, Duration: d})
}

// Play sends a source in real time until it ends (nil), ctx ends, or the connection closes.
// paused, when it returns true, holds the audio (nothing is read meanwhile).
func (v *Conn) Play(ctx context.Context, src Source, paused func() bool) error {
	start := time.Now()
	var sent time.Duration
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if v.closed.Load() {
			return errors.New("left voice")
		}
		if paused != nil && paused() {
			t := time.Now()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
			start = start.Add(time.Since(t))
			continue
		}
		p, err := src.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		d := OpusDuration(p)
		if err := v.Write(p, d); err != nil {
			return err
		}
		sent += d
		// stay ~60 ms ahead of real time, never further (smooth for listeners, quick to pause/skip)
		if ahead := sent - time.Since(start) - 60*time.Millisecond; ahead > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(ahead):
			}
		}
	}
}

// Leave leaves the voice channel.
func (v *Conn) Leave() {
	if v.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	v.sig.Leave(ctx)
	v.close()
}

func (v *Conn) close() {
	if v.closed.Swap(true) {
		return
	}
	for _, off := range v.offs {
		off()
	}
	v.pc.Close()
}
