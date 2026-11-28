package voice

import (
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// tclient is a minimal voice client: it answers the server's offers and can send a fake Opus stream.
type tclient struct {
	t     *testing.T
	sfu   *SFU
	token string
	pc    *webrtc.PeerConnection
	local *webrtc.TrackLocalStaticSample

	mu     sync.Mutex
	from   map[string]*atomic.Int64 // stream id (sender token) -> packets received
	offers atomic.Int64
	// on gets every other event (screen share tests).
	on func(typ string, d any)
	// done is set when the test ends (late offers are then ignored).
	done atomic.Bool
}

func newSFU(t *testing.T) *SFU {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Options{UDPConn: conn, Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(); conn.Close() })
	return s
}

func clientAPI() *webrtc.API {
	me := &webrtc.MediaEngine{}
	me.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, PayloadType: 111}, webrtc.RTPCodecTypeAudio)
	me.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: audioLevelURI}, webrtc.RTPCodecTypeAudio)
	se := webrtc.SettingEngine{}
	se.SetIncludeLoopbackCandidate(true)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	return webrtc.NewAPI(webrtc.WithMediaEngine(me), webrtc.WithSettingEngine(se))
}

func join(t *testing.T, s *SFU, ch int64, token string) *tclient {
	c := &tclient{t: t, sfu: s, token: token, from: map[string]*atomic.Int64{}}
	pc, err := clientAPI().NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	c.pc = pc
	t.Cleanup(func() { c.done.Store(true); pc.Close() })
	c.local, _ = webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "mic", token)
	pc.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		c.mu.Lock()
		n := c.from[tr.StreamID()]
		if n == nil {
			n = &atomic.Int64{}
			c.from[tr.StreamID()] = n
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
	offer, err := s.Join(ch, token, c, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(offer, "a=candidate") {
		t.Fatal("offer has no candidates")
	}
	c.answer(offer, true)
	return c
}

func (c *tclient) answer(offer string, first bool) {
	if err := c.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		if c.done.Load() || c.pc.ConnectionState() == webrtc.PeerConnectionStateClosed {
			return // the test already ended
		}
		c.t.Error(err)
		return
	}
	if first {
		if _, err := c.pc.AddTrack(c.local); err != nil {
			c.t.Error(err)
		}
	}
	ans, _ := c.pc.CreateAnswer(nil)
	g := webrtc.GatheringCompletePromise(c.pc)
	c.pc.SetLocalDescription(ans)
	<-g
	if err := c.sfu.Answer(c.token, c.pc.LocalDescription().SDP); err != nil {
		c.t.Error(err)
	}
}

func (c *tclient) Send(typ string, d any) {
	if typ == "voice.offer" {
		c.offers.Add(1)
		sdp := d.(map[string]any)["sdp"].(string)
		go c.answer(sdp, false)
		return
	}
	if c.on != nil {
		c.on(typ, d)
	}
}

func (c *tclient) got(from string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := c.from[from]; n != nil {
		return n.Load()
	}
	return 0
}

// talk sends fake 20 ms Opus frames until stop is closed.
func (c *tclient) talk(stop chan struct{}) {
	go func() {
		tk := time.NewTicker(20 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				c.local.WriteSample(media.Sample{Data: []byte{0xfc, 0xff, 0xfe}, Duration: 20 * time.Millisecond})
			}
		}
	}()
}

func eventually(t *testing.T, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out: %s", what)
}

func TestForwardBetweenTwo(t *testing.T) {
	s := newSFU(t)
	changes := atomic.Int64{}
	s.OnChange = func(int64) { changes.Add(1) }
	a := join(t, s, 1, "alice")
	b := join(t, s, 1, "bob")
	stop := make(chan struct{})
	defer close(stop)
	a.talk(stop)
	b.talk(stop)
	eventually(t, "bob hears alice", func() bool { return b.got("alice") > 10 })
	eventually(t, "alice hears bob", func() bool { return a.got("bob") > 10 })
	if a.got("alice") != 0 || b.got("bob") != 0 {
		t.Fatal("someone hears themselves")
	}
	if got := s.Participants(1); len(got) != 2 || got[0].Token != "alice" {
		t.Fatalf("participants %+v", got)
	}
	if changes.Load() < 2 {
		t.Fatal("no change events")
	}
}

func TestThreeAndLeave(t *testing.T) {
	s := newSFU(t)
	a := join(t, s, 1, "a")
	b := join(t, s, 1, "b")
	c := join(t, s, 1, "c")
	other := join(t, s, 2, "x") // another channel hears nothing
	stop := make(chan struct{})
	defer close(stop)
	a.talk(stop)
	eventually(t, "b and c hear a", func() bool { return b.got("a") > 10 && c.got("a") > 10 })
	if other.got("a") != 0 {
		t.Fatal("other channel hears a")
	}
	s.Leave("b", "left")
	if s.Count(1) != 2 || s.Channel("b") != 0 {
		t.Fatal("b still in channel")
	}
	before := c.got("a")
	eventually(t, "c still hears a after b left", func() bool { return c.got("a") > before+10 })
}

func TestDeafenAndServerMute(t *testing.T) {
	s := newSFU(t)
	a := join(t, s, 1, "a")
	b := join(t, s, 1, "b")
	stop := make(chan struct{})
	defer close(stop)
	a.talk(stop)
	eventually(t, "b hears a", func() bool { return b.got("a") > 5 })

	s.SetSelf("b", false, true) // b deafens: the server stops forwarding to b
	time.Sleep(200 * time.Millisecond)
	n := b.got("a")
	time.Sleep(400 * time.Millisecond)
	if b.got("a") > n+2 {
		t.Fatal("deafened b still receives")
	}
	s.SetSelf("b", false, false)
	eventually(t, "b hears again", func() bool { return b.got("a") > n+5 })

	yes := true
	s.SetServer("a", &yes, nil) // a server-muted: dropped at the server
	time.Sleep(200 * time.Millisecond)
	n = b.got("a")
	time.Sleep(400 * time.Millisecond)
	if b.got("a") > n+2 {
		t.Fatal("server-muted a still forwarded")
	}
}

func TestRejoinReplacesAndGrace(t *testing.T) {
	s := newSFU(t)
	leaves := make(chan string, 4)
	s.OnLeave = func(_ int64, tok string, _ Sink, reason string) { leaves <- tok + ":" + reason }
	a := join(t, s, 1, "a")
	join(t, s, 2, "a") // same account joins another channel: replaces
	if got := <-leaves; got != "a:replaced" {
		t.Fatalf("leave %q", got)
	}
	if s.Channel("a") != 2 || s.Count(1) != 0 {
		t.Fatal("not moved")
	}
	_ = a
	p := s.peer("a")
	s.Orphan("a", p.sink)
	if !s.Adopt("a", p.sink) {
		t.Fatal("adopt failed")
	}
	if s.Orphan("a", &tclient{}); s.peer("a").orphan != nil {
		t.Fatal("orphaned by a connection that does not own voice")
	}
}

func TestBitrateCap(t *testing.T) {
	s := newSFU(t)
	s.Bitrate = func(int64) int { return 64 }
	c := &tclient{}
	offer, err := s.Join(1, "a", c, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(offer, "maxaveragebitrate=64000") {
		t.Fatal("bitrate cap not in offer")
	}
}

func TestAnswerTimeoutRemoves(t *testing.T) {
	s := newSFU(t)
	if _, err := s.Join(1, "lazy", &tclient{}, false, false); err != nil {
		t.Fatal(err)
	}
	p := s.peer("lazy")
	p.mu.Lock()
	p.answerTimer.Reset(50 * time.Millisecond)
	p.mu.Unlock()
	eventually(t, "lazy removed", func() bool { return s.Channel("lazy") == 0 })
}

func TestSpeakingHoldAndMute(t *testing.T) {
	s := newSFU(t)
	ev := make(chan bool, 8)
	s.OnSpeaking = func(_ int64, _ string, on bool) { ev <- on }
	if _, err := s.Join(1, "a", &tclient{}, false, false); err != nil {
		t.Fatal(err)
	}
	p := s.peer("a")
	p.lastVoice.Store(time.Now().UnixNano())
	if on := <-ev; !on {
		t.Fatal("expected speaking on")
	}
	if on := <-ev; on {
		t.Fatal("expected speaking off after hold")
	}
	s.SetSelf("a", true, false)
	p.lastVoice.Store(time.Now().UnixNano())
	select {
	case <-ev:
		t.Fatal("muted person shown as speaking")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestAddCandidates(t *testing.T) {
	sdp := "v=0\r\na=candidate:1 1 udp 2130706431 192.168.1.5 7700 typ host\r\na=end-of-candidates\r\n"
	got := addCandidates(sdp, []string{"203.0.113.9", "192.168.1.5", "::1", "bogus"})
	if !strings.Contains(got, "203.0.113.9 7700 typ host") || strings.Count(got, "a=candidate") != 2 {
		t.Fatalf("got %q", got)
	}
}

// A stage listener is never forwarded, even while talking; invited up, they are heard again.
func TestStageListenerDropped(t *testing.T) {
	s := newSFU(t)
	a := join(t, s, 1, "a")
	b := join(t, s, 1, "b")
	stop := make(chan struct{})
	defer close(stop)
	yes, no := true, false
	s.SetStage("a", &yes, nil)
	a.talk(stop)
	time.Sleep(600 * time.Millisecond)
	if n := b.got("a"); n > 2 {
		t.Fatalf("listener a forwarded %d packets", n)
	}
	s.SetStage("a", &no, nil)
	eventually(t, "b hears a after the invite up", func() bool { return b.got("a") > 5 })
}
