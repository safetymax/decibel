package voice

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func videoAPI() *webrtc.API {
	me := &webrtc.MediaEngine{}
	fb := []webrtc.RTCPFeedback{{Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "transport-cc"}}
	me.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000, RTCPFeedback: fb}, PayloadType: 96}, webrtc.RTPCodecTypeVideo)
	me.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: shareOpus, PayloadType: 111}, webrtc.RTPCodecTypeAudio)
	ir := &interceptor.Registry{}
	webrtc.RegisterDefaultInterceptors(me, ir)
	se := webrtc.SettingEngine{}
	se.SetIncludeLoopbackCandidate(true)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	return webrtc.NewAPI(webrtc.WithMediaEngine(me), webrtc.WithSettingEngine(se), webrtc.WithInterceptorRegistry(ir))
}

// screenClient: a voice tclient plus an upload connection (fake VP8 frames) and a watch connection.
type screenClient struct {
	*tclient
	pub    *webrtc.PeerConnection
	sub    *webrtc.PeerConnection
	mu     sync.Mutex
	video  map[string]*atomic.Int64
	audio  map[string]*atomic.Int64
	closed atomic.Int64
	stop   chan struct{}
}

func screenJoin(t *testing.T, s *SFU, ch int64, token string) *screenClient {
	c := &screenClient{tclient: join(t, s, ch, token), video: map[string]*atomic.Int64{}, audio: map[string]*atomic.Int64{}, stop: make(chan struct{})}
	t.Cleanup(func() { close(c.stop) })
	c.on = func(typ string, d any) {
		switch typ {
		case "voice.screen.offer":
			go c.answerSub(d.(map[string]any)["sdp"].(string))
		case "voice.screen.closed":
			c.closed.Add(1)
			c.mu.Lock()
			if c.sub != nil {
				c.sub.Close()
				c.sub = nil
			}
			c.mu.Unlock()
		}
	}
	return c
}

func (c *screenClient) answerSub(offer string) {
	c.mu.Lock()
	if c.sub == nil {
		pc, err := videoAPI().NewPeerConnection(webrtc.Configuration{})
		if err != nil {
			c.mu.Unlock()
			c.t.Error(err)
			return
		}
		pc.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
			c.mu.Lock()
			m := c.video
			if tr.Kind() == webrtc.RTPCodecTypeAudio {
				m = c.audio
			}
			n := m[tr.StreamID()]
			if n == nil {
				n = &atomic.Int64{}
				m[tr.StreamID()] = n
			}
			c.mu.Unlock()
			b := make([]byte, 1500)
			for {
				if _, _, err := tr.Read(b); err != nil {
					return
				}
				n.Add(1)
			}
		})
		c.sub = pc
	}
	pc := c.sub
	c.mu.Unlock()
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		c.t.Error(err)
		return
	}
	ans, _ := pc.CreateAnswer(nil)
	g := webrtc.GatheringCompletePromise(pc)
	pc.SetLocalDescription(ans)
	<-g
	if err := c.sfu.ScreenAnswer(c.token, "sub", pc.LocalDescription().SDP); err != nil {
		c.t.Error(err)
	}
}

// share starts an upload that sends fake VP8 frames at 30 fps.
func (c *screenClient) share(quality string) { c.shareWith(quality, false) }

// shareWith: sound = also send fake Opus frames in the offered audio slot.
func (c *screenClient) shareWith(quality string, sound bool) {
	offer, err := c.sfu.ScreenStartWith(c.token, quality, sound)
	if err != nil {
		c.t.Fatal(err)
	}
	if !strings.Contains(offer, "b=AS:") {
		c.t.Fatal("offer has no bitrate cap")
	}
	pc, err := videoAPI().NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { pc.Close() })
	c.pub = pc
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		c.t.Fatal(err)
	}
	tr, _ := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}, "screen", c.token)
	if _, err := pc.AddTrack(tr); err != nil { // reuses the offered video slot
		c.t.Fatal(err)
	}
	var atr *webrtc.TrackLocalStaticSample
	if sound {
		atr, _ = webrtc.NewTrackLocalStaticSample(shareOpus, "sound", c.token)
		if _, err := pc.AddTrack(atr); err != nil {
			c.t.Fatal(err)
		}
	}
	ans, _ := pc.CreateAnswer(nil)
	g := webrtc.GatheringCompletePromise(pc)
	pc.SetLocalDescription(ans)
	<-g
	if err := c.sfu.ScreenAnswer(c.token, "pub", pc.LocalDescription().SDP); err != nil {
		c.t.Fatal(err)
	}
	go func() {
		tk := time.NewTicker(33 * time.Millisecond)
		defer tk.Stop()
		frame := make([]byte, 3000)
		for {
			select {
			case <-c.stop:
				return
			case <-tk.C:
				tr.WriteSample(media.Sample{Data: frame, Duration: 33 * time.Millisecond})
				if atr != nil {
					atr.WriteSample(media.Sample{Data: []byte{0xfc, 0xff, 0xfe}, Duration: 20 * time.Millisecond})
				}
			}
		}
	}()
}

func (c *screenClient) gotVideo(from string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := c.video[from]; n != nil {
		return n.Load()
	}
	return 0
}

func (c *screenClient) gotAudio(from string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := c.audio[from]; n != nil {
		return n.Load()
	}
	return 0
}

// Shared sound reaches watchers whose app asks for it; older apps (no audio flag) get video only.
func TestScreenShareAudio(t *testing.T) {
	s := newSFU(t)
	a := screenJoin(t, s, 1, "alice")
	b := screenJoin(t, s, 1, "bob")
	c := screenJoin(t, s, 1, "carol")
	a.shareWith("1080p30", true)
	if ps := s.Participants(1); !ps[0].ShareAudio && !ps[1].ShareAudio && !ps[2].ShareAudio {
		t.Fatal("share should be marked with sound")
	}
	if err := s.ScreenWatchWith("bob", "alice", true); err != nil {
		t.Fatal(err)
	}
	if err := s.ScreenWatch("carol", "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bob gets alice's sound", func() bool { return b.gotAudio("alice") > 10 && b.gotVideo("alice") > 10 })
	waitFor(t, "carol gets video", func() bool { return c.gotVideo("alice") > 10 })
	if n := c.gotAudio("alice"); n != 0 {
		t.Fatalf("an old app got %d sound packets", n)
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func sharing(s *SFU, ch int64, tok string) bool {
	for _, p := range s.Participants(ch) {
		if p.Token == tok {
			return p.Sharing
		}
	}
	return false
}

func TestScreenShareWatchUnwatch(t *testing.T) {
	s := newSFU(t)
	a := screenJoin(t, s, 1, "alice")
	b := screenJoin(t, s, 1, "bob")
	c := screenJoin(t, s, 1, "carol")
	a.share("1080p30")
	if !sharing(s, 1, "alice") {
		t.Fatal("alice should be marked as sharing")
	}
	if err := b.sfu.ScreenWatch("bob", "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bob gets alice's video", func() bool { return b.gotVideo("alice") > 20 })
	if c.gotVideo("alice") != 0 {
		t.Fatal("carol didn't ask to watch but got video")
	}
	waitFor(t, "a keyframe request", func() bool { st := s.ScreenStats(); return len(st) == 1 && st[0].Keyframes >= 1 })
	if st := s.ScreenStats(); len(st[0].Watchers) != 1 || st[0].Watchers[0] != "bob" {
		t.Fatalf("watchers: %v", st[0].Watchers)
	}
	s.ScreenUnwatch("bob", "alice")
	waitFor(t, "bob's watch connection closed", func() bool { return b.closed.Load() == 1 })
	if st := s.ScreenStats(); len(st[0].Watchers) != 0 {
		t.Fatalf("watchers after unwatch: %v", st[0].Watchers)
	}
	// Voice still works the whole time.
	if a.offers.Load() > 2 {
		t.Fatalf("screen share renegotiated voice %d times", a.offers.Load())
	}
}

func TestScreenShareEndsWhenSharerLeaves(t *testing.T) {
	s := newSFU(t)
	a := screenJoin(t, s, 1, "alice")
	b := screenJoin(t, s, 1, "bob")
	a.share("720p30")
	if err := s.ScreenWatch("bob", "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bob gets video", func() bool { return b.gotVideo("alice") > 5 })
	s.Leave("alice", "left")
	waitFor(t, "bob's watch connection closed", func() bool { return b.closed.Load() == 1 })
	if len(s.ScreenStats()) != 0 {
		t.Fatal("share still listed after the sharer left voice")
	}
}

func TestScreenStopClearsFlagAndWatchers(t *testing.T) {
	s := newSFU(t)
	a := screenJoin(t, s, 1, "alice")
	b := screenJoin(t, s, 1, "bob")
	a.share("1080p60")
	if err := s.ScreenWatch("bob", "alice"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "bob gets video", func() bool { return b.gotVideo("alice") > 5 })
	s.ScreenStop("alice")
	waitFor(t, "bob's watch connection closed", func() bool { return b.closed.Load() == 1 })
	if sharing(s, 1, "alice") {
		t.Fatal("still marked as sharing")
	}
}

func TestScreenRules(t *testing.T) {
	s := newSFU(t)
	screenJoin(t, s, 1, "alice")
	screenJoin(t, s, 2, "dave")
	if _, err := s.ScreenStart("alice", "4k240"); err != ErrBadQuality {
		t.Fatalf("bad quality: %v", err)
	}
	if _, err := s.ScreenStart("nobody", "720p30"); err != ErrNotInVoice {
		t.Fatalf("not in voice: %v", err)
	}
	if err := s.ScreenWatch("dave", "alice"); err != ErrNotSharing {
		t.Fatalf("not sharing: %v", err)
	}
	if _, err := s.ScreenStart("alice", "720p30"); err != nil {
		t.Fatal(err)
	}
	if err := s.ScreenWatch("dave", "alice"); err != ErrOtherChannel {
		t.Fatalf("other channel: %v", err)
	}
}

func TestWithVideoBitrate(t *testing.T) {
	in := "v=0\r\nm=audio 9 UDP 111\r\nc=IN IP4 0.0.0.0\r\nm=video 9 UDP 96\r\nc=IN IP4 0.0.0.0\r\nb=AS:100\r\na=mid:1\r\n"
	out := withVideoBitrate(in, 6000)
	if strings.Count(out, "b=AS:") != 1 || !strings.Contains(out, "c=IN IP4 0.0.0.0\r\nb=AS:6000\r\nb=TIAS:6000000\r\na=mid:1") {
		t.Fatalf("got %q", out)
	}
	// libwebrtc bitrate hints on the VP8 entry (with or without an existing fmtp line).
	in2 := "m=video 9 UDP 96\r\nc=IN IP4 0.0.0.0\r\na=rtpmap:96 VP8/90000\r\na=rtcp-fb:96 nack\r\na=ssrc:1\r\n"
	out2 := withVideoBitrate(in2, 8000)
	if !strings.Contains(out2, "a=rtcp-fb:96 nack\r\na=fmtp:96 x-google-start-bitrate=4800;x-google-min-bitrate=1000;x-google-max-bitrate=8000\r\na=ssrc:1") {
		t.Fatalf("hints: %q", out2)
	}
	out3 := withVideoBitrate("m=video 9 UDP 96\r\nc=IN IP4 0.0.0.0\r\na=rtpmap:96 VP8/90000\r\na=fmtp:96 foo=1\r\n", 2000)
	if !strings.Contains(out3, "a=fmtp:96 foo=1;x-google-start-bitrate=1200;x-google-min-bitrate=250;x-google-max-bitrate=2000") {
		t.Fatalf("existing fmtp: %q", out3)
	}
}
