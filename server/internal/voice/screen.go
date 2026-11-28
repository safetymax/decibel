package voice

// Screen share (M2b). Separate from the voice connection so voice never renegotiates because of
// video. Each person can have two screen connections, both offered by the server:
//   - pub: their own upload while they share (one receive-only VP8 slot; never renegotiated),
//   - sub: the streams they watch (send tracks added and removed with renegotiation, like voice).
// Watching is opt-in per stream, so nobody downloads video they don't look at. Video gets the
// interceptors voice doesn't need: NACK (retransmissions), RTCP reports and transport-wide
// congestion feedback, so the sharer's encoder can use the bandwidth that really exists.

import (
	"errors"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// Share qualities the clients may ask for (resolution and frame rate are the sharer's job).
var shareQualities = map[string]bool{"720p30": true, "1080p30": true, "1080p60": true}

// keyframeGap: at most one keyframe request per 2 s. Keyframes are several times bigger than other
// frames; asking for them often (every 500 ms before) left the encoder little bitrate for the rest,
// which looked heavily compressed.
const keyframeGap = 2 * time.Second

var vp8 = webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}
var shareOpus = webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1;stereo=1;sprop-stereo=1"}

// pub is one person's screen upload.
type pub struct {
	sfu     *SFU
	token   string
	channel int64
	quality string
	audio   bool // the sharer offered sound (an audio slot is in the upload offer)
	pc      *webrtc.PeerConnection

	mu          sync.Mutex
	answered    bool
	answerTimer *time.Timer
	closed      bool

	ssrc      atomic.Uint32
	targets   atomic.Pointer[[]*webrtc.TrackLocalStaticRTP]
	atargets  atomic.Pointer[[]*webrtc.TrackLocalStaticRTP] // sound copies
	lastKey   atomic.Int64
	keyframes atomic.Uint64
	pktIn     atomic.Uint64
	bytesIn   atomic.Uint64
}

// sub is one person's connection for the streams they watch.
type sub struct {
	sfu   *SFU
	token string
	pc    *webrtc.PeerConnection

	mu          sync.Mutex
	out         map[string]*outTrack // sharer token -> our copy of their video
	negotiating bool
	pending     bool
	answerTimer *time.Timer
	closed      bool
}

// ScreenStats is a debug snapshot of one share.
type ScreenStats struct {
	Token     string   `json:"token"`
	Channel   int64    `json:"channel_id"`
	Quality   string   `json:"quality"`
	State     string   `json:"state"`
	PacketsIn uint64   `json:"packets_in"`
	BytesIn   uint64   `json:"bytes_in"`
	Keyframes uint64   `json:"keyframe_requests"`
	Watchers  []string `json:"watchers"`
}

var (
	ErrNotInVoice   = errors.New("not in voice")
	ErrNotSharing   = errors.New("that person is not sharing")
	ErrBadQuality   = errors.New("unknown quality")
	ErrOtherChannel = errors.New("not in the same voice channel")
)

// ScreenStart begins token's share and returns the offer for the upload connection.
// Sharing again replaces the previous share (new quality, new source).
func (s *SFU) ScreenStart(token, quality string) (string, error) { return s.ScreenStartWith(token, quality, false) }

// ScreenStartWith: audio adds a receive slot for the shared sound (app or system audio).
func (s *SFU) ScreenStartWith(token, quality string, audio bool) (string, error) {
	if !shareQualities[quality] {
		return "", ErrBadQuality
	}
	vp := s.peer(token)
	if vp == nil {
		return "", ErrNotInVoice
	}
	s.ScreenStop(token)
	pc, err := s.vapi.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return "", err
	}
	if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		pc.Close()
		return "", err
	}
	if audio {
		if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
			pc.Close()
			return "", err
		}
	}
	p := &pub{sfu: s, token: token, channel: vp.channel, quality: quality, audio: audio, pc: pc}
	pc.OnTrack(func(t *webrtc.TrackRemote, r *webrtc.RTPReceiver) { go p.forward(t, r) })
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		log.Printf("screen: %s upload %s", short(token), st)
		if st == webrtc.PeerConnectionStateFailed {
			s.endPub(p, "failed")
		}
	})
	s.mu.Lock()
	s.pubs[token] = p
	s.mu.Unlock()

	offer, err := pc.CreateOffer(nil)
	if err == nil {
		gathered := webrtc.GatheringCompletePromise(pc)
		if err = pc.SetLocalDescription(offer); err == nil {
			select {
			case <-gathered:
			case <-time.After(3 * time.Second):
			}
		}
	}
	if err != nil {
		s.endPub(p, "failed")
		return "", err
	}
	p.mu.Lock()
	p.answerTimer = time.AfterFunc(answerDeadline, func() { s.endPub(p, "failed") })
	p.mu.Unlock()
	sdp := withVideoBitrate(pc.LocalDescription().SDP, s.shareKbps())
	if s.Announce != nil {
		sdp = addCandidates(sdp, s.Announce())
	}
	s.update(token, func(st *Participant) { st.Sharing, st.ShareQuality, st.ShareAudio = true, quality, audio })
	log.Printf("screen: %s shares in ch %d (%s)", short(token), vp.channel, quality)
	return sdp, nil
}

func (s *SFU) shareKbps() int {
	if s.ShareKbps != nil {
		if k := s.ShareKbps(); k > 0 {
			return k
		}
	}
	return 8000
}

// ScreenAnswer applies the client's answer for its upload ("pub") or watch ("sub") connection.
func (s *SFU) ScreenAnswer(token, kind, sdp string) error {
	desc := webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}
	s.mu.Lock()
	p, w := s.pubs[token], s.subs[token]
	s.mu.Unlock()
	switch kind {
	case "pub":
		if p == nil {
			return ErrNotSharing
		}
		p.mu.Lock()
		if p.answered {
			p.mu.Unlock()
			return errors.New("no offer pending")
		}
		err := p.pc.SetRemoteDescription(desc)
		p.answered = true
		if p.answerTimer != nil {
			p.answerTimer.Stop()
		}
		p.mu.Unlock()
		if err != nil {
			s.endPub(p, "failed")
		}
		return err
	case "sub":
		if w == nil {
			return errors.New("not watching")
		}
		w.mu.Lock()
		if !w.negotiating {
			w.mu.Unlock()
			return errors.New("no offer pending")
		}
		err := w.pc.SetRemoteDescription(desc)
		if w.answerTimer != nil {
			w.answerTimer.Stop()
			w.answerTimer = nil
		}
		w.negotiating = false
		again := w.pending
		w.pending = false
		w.mu.Unlock()
		if err != nil {
			s.endSub(w)
			return err
		}
		if again {
			w.renegotiate()
		}
		return nil
	}
	return errors.New("kind must be pub or sub")
}

// ScreenStop ends token's share (watchers lose the stream).
func (s *SFU) ScreenStop(token string) {
	s.mu.Lock()
	p := s.pubs[token]
	s.mu.Unlock()
	if p != nil {
		s.endPub(p, "stopped")
	}
}

func (s *SFU) endPub(p *pub, reason string) {
	s.mu.Lock()
	if s.pubs[p.token] != p {
		s.mu.Unlock()
		return
	}
	delete(s.pubs, p.token)
	watchers := []*sub{}
	for _, w := range s.subs {
		watchers = append(watchers, w)
	}
	s.mu.Unlock()
	p.mu.Lock()
	p.closed = true
	if p.answerTimer != nil {
		p.answerTimer.Stop()
	}
	p.mu.Unlock()
	go p.pc.Close()
	log.Printf("screen: %s stopped sharing (%s, %d packets)", short(p.token), reason, p.pktIn.Load())
	for _, w := range watchers {
		if w.removeOut(p.token) {
			s.subMaybeEnd(w)
		}
	}
	s.update(p.token, func(st *Participant) { st.Sharing, st.ShareQuality, st.ShareAudio, st.ShareClips = false, "", false, false })
}

// ScreenWatch starts sending sharer's stream to token. The offer arrives as a "voice.screen.offer" event.
func (s *SFU) ScreenWatch(token, sharer string) error { return s.ScreenWatchWith(token, sharer, false) }

// ScreenWatchWith: audio = the watcher's app can play shared sound (older apps can't: they get video only).
func (s *SFU) ScreenWatchWith(token, sharer string, audio bool) error {
	me, them := s.peer(token), s.peer(sharer)
	if me == nil {
		return ErrNotInVoice
	}
	s.mu.Lock()
	p := s.pubs[sharer]
	w := s.subs[token]
	s.mu.Unlock()
	if p == nil || them == nil {
		return ErrNotSharing
	}
	if them.channel != me.channel || token == sharer {
		return ErrOtherChannel
	}
	if w == nil {
		pc, err := s.vapi.NewPeerConnection(webrtc.Configuration{})
		if err != nil {
			return err
		}
		w = &sub{sfu: s, token: token, pc: pc, out: map[string]*outTrack{}}
		pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
			log.Printf("screen: %s watch connection %s", short(token), st)
			if st == webrtc.PeerConnectionStateFailed {
				s.endSub(w)
			}
		})
		s.mu.Lock()
		if old := s.subs[token]; old != nil { // raced with another watch call
			s.mu.Unlock()
			pc.Close()
			w = old
		} else {
			s.subs[token] = w
			s.mu.Unlock()
		}
	}
	added, err := w.addOut(sharer, audio && p.audio)
	if err != nil {
		return err
	}
	if added {
		s.rebuildPub(sharer)
		w.renegotiate()
		// Ask for a keyframe once the watcher is connected (receivers also send PLI themselves).
		time.AfterFunc(700*time.Millisecond, func() { p.keyframe() })
	}
	return nil
}

// ScreenUnwatch stops sending sharer's stream to token.
func (s *SFU) ScreenUnwatch(token, sharer string) {
	s.mu.Lock()
	w := s.subs[token]
	s.mu.Unlock()
	if w == nil {
		return
	}
	if w.removeOut(sharer) {
		s.rebuildPub(sharer)
		s.subMaybeEnd(w)
	}
}

// Watching lists whose streams token watches.
func (s *SFU) Watching(token string) []string {
	s.mu.Lock()
	w := s.subs[token]
	s.mu.Unlock()
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]string, 0, len(w.out))
	for t := range w.out {
		out = append(out, t)
	}
	return out
}

// subMaybeEnd closes a watch connection with nothing left to watch, else renegotiates it.
func (s *SFU) subMaybeEnd(w *sub) {
	w.mu.Lock()
	empty := len(w.out) == 0
	w.mu.Unlock()
	if empty {
		s.endSub(w)
	} else {
		w.renegotiate()
	}
}

func (s *SFU) endSub(w *sub) {
	s.mu.Lock()
	if s.subs[w.token] != w {
		s.mu.Unlock()
		return
	}
	delete(s.subs, w.token)
	s.mu.Unlock()
	w.mu.Lock()
	w.closed = true
	if w.answerTimer != nil {
		w.answerTimer.Stop()
	}
	from := make([]string, 0, len(w.out))
	for t := range w.out {
		from = append(from, t)
	}
	w.out = map[string]*outTrack{}
	w.mu.Unlock()
	go w.pc.Close()
	for _, t := range from {
		s.rebuildPub(t)
	}
	s.send(w.token, "voice.screen.closed", map[string]any{})
}

// screenLeave ends everything screen-related for someone who left voice.
func (s *SFU) screenLeave(token string) {
	s.ScreenStop(token)
	s.mu.Lock()
	w := s.subs[token]
	s.mu.Unlock()
	if w != nil {
		s.endSub(w)
	}
}

// rebuildPub recomputes which watch connections get sharer's packets.
func (s *SFU) rebuildPub(sharer string) {
	s.mu.Lock()
	p := s.pubs[sharer]
	ws := make([]*sub, 0, len(s.subs))
	for _, w := range s.subs {
		ws = append(ws, w)
	}
	s.mu.Unlock()
	if p == nil {
		return
	}
	ts, as := []*webrtc.TrackLocalStaticRTP{}, []*webrtc.TrackLocalStaticRTP{}
	for _, w := range ws {
		w.mu.Lock()
		if o := w.out[sharer]; o != nil {
			ts = append(ts, o.track)
			if o.audio != nil {
				as = append(as, o.audio)
			}
		}
		w.mu.Unlock()
	}
	p.targets.Store(&ts)
	p.atargets.Store(&as)
}

// ScreenStats returns a debug snapshot of every share.
func (s *SFU) ScreenStats() []ScreenStats {
	s.mu.Lock()
	ps := make([]*pub, 0, len(s.pubs))
	for _, p := range s.pubs {
		ps = append(ps, p)
	}
	s.mu.Unlock()
	out := []ScreenStats{}
	for _, p := range ps {
		st := ScreenStats{Token: p.token, Channel: p.channel, Quality: p.quality, State: p.pc.ConnectionState().String(),
			PacketsIn: p.pktIn.Load(), BytesIn: p.bytesIn.Load(), Keyframes: p.keyframes.Load(), Watchers: []string{}}
		s.mu.Lock()
		for t, w := range s.subs {
			w.mu.Lock()
			if w.out[p.token] != nil {
				st.Watchers = append(st.Watchers, t)
			}
			w.mu.Unlock()
		}
		s.mu.Unlock()
		out = append(out, st)
	}
	return out
}

// send delivers an event to token's chat connection (through their voice participant).
func (s *SFU) send(token, t string, d any) {
	if p := s.peer(token); p != nil {
		p.mu.Lock()
		sink := p.sink
		p.mu.Unlock()
		if sink != nil {
			sink.Send(t, d)
		}
	}
}

// ---- pub ----

func (p *pub) forward(t *webrtc.TrackRemote, r *webrtc.RTPReceiver) {
	isAudio := t.Kind() == webrtc.RTPCodecTypeAudio
	if !isAudio {
		p.ssrc.Store(uint32(t.SSRC()))
	}
	go func() { // RTCP from the sharer (reports); the interceptors use it
		b := make([]byte, 1500)
		for {
			if _, _, err := r.Read(b); err != nil {
				return
			}
		}
	}()
	buf := make([]byte, 1500)
	var pkt rtp.Packet
	// Video may use twice the server's share cap (bursts on keyframes); sound like a voice.
	limit := newBucket(float64(p.sfu.shareKbps())*1000/8*2, float64(p.sfu.shareKbps())*1000/8, nil)
	if isAudio {
		limit = newBucket(AudioBytesPerSec, audioBurst, nil)
	}
	for {
		n, _, err := t.Read(buf)
		if err != nil {
			return
		}
		if !limit.allow(n) {
			continue
		}
		if err := pkt.Unmarshal(buf[:n]); err != nil {
			continue
		}
		if isAudio {
			pkt.Header.Extension = false
			pkt.Header.Extensions = nil
			if as := p.atargets.Load(); as != nil {
				for _, dst := range *as {
					dst.WriteRTP(&pkt)
				}
			}
			continue
		}
		p.pktIn.Add(1)
		p.bytesIn.Add(uint64(n))
		// Extension ids are per connection: don't pass the sharer's on to watchers.
		pkt.Header.Extension = false
		pkt.Header.Extensions = nil
		ts := p.targets.Load()
		if ts == nil {
			continue
		}
		for _, dst := range *ts {
			dst.WriteRTP(&pkt)
		}
	}
}

// keyframe asks the sharer for a full picture (rate-limited).
func (p *pub) keyframe() {
	now := time.Now().UnixNano()
	last := p.lastKey.Load()
	if now-last < int64(keyframeGap) || !p.lastKey.CompareAndSwap(last, now) {
		return
	}
	ssrc := p.ssrc.Load()
	if ssrc == 0 {
		return
	}
	p.keyframes.Add(1)
	p.pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: ssrc}})
}

// ---- sub ----

// addOut adds a send track for sharer's stream (and its sound when withAudio); false if it was already there.
func (w *sub) addOut(sharer string, withAudio bool) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false, errors.New("closed")
	}
	if w.out[sharer] != nil {
		return false, nil
	}
	t, err := webrtc.NewTrackLocalStaticRTP(vp8, "v-"+sharer, sharer)
	if err != nil {
		return false, err
	}
	snd, err := w.pc.AddTrack(t)
	if err != nil {
		return false, err
	}
	o := &outTrack{track: t, sender: snd}
	if withAudio {
		// same stream id as the video, so the watcher's app plays them together
		if at, err := webrtc.NewTrackLocalStaticRTP(shareOpus, "a-"+sharer, sharer); err == nil {
			if as, err := w.pc.AddTrack(at); err == nil {
				o.audio, o.audioSender = at, as
				go func() { // drain RTCP for the sound sender
					for {
						if _, _, err := as.ReadRTCP(); err != nil {
							return
						}
					}
				}()
			}
		}
	}
	w.out[sharer] = o
	go w.readRTCP(sharer, snd)
	return true, nil
}

// readRTCP passes the watcher's picture-loss reports on to the sharer.
func (w *sub) readRTCP(sharer string, snd *webrtc.RTPSender) {
	for {
		pkts, _, err := snd.ReadRTCP()
		if err != nil {
			return
		}
		for _, pk := range pkts {
			switch pk.(type) {
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				w.sfu.mu.Lock()
				p := w.sfu.pubs[sharer]
				w.sfu.mu.Unlock()
				if p != nil {
					p.keyframe()
				}
			}
		}
	}
}

func (w *sub) removeOut(sharer string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	o := w.out[sharer]
	if o == nil {
		return false
	}
	if !w.closed {
		w.pc.RemoveTrack(o.sender)
		if o.audioSender != nil {
			w.pc.RemoveTrack(o.audioSender)
		}
	}
	delete(w.out, sharer)
	return true
}

func (w *sub) renegotiate() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	if w.negotiating {
		w.pending = true
		w.mu.Unlock()
		return
	}
	w.negotiating = true
	offer, err := w.pc.CreateOffer(nil)
	if err == nil {
		gathered := webrtc.GatheringCompletePromise(w.pc)
		if err = w.pc.SetLocalDescription(offer); err == nil {
			select {
			case <-gathered:
			case <-time.After(3 * time.Second):
			}
		}
	}
	var sdp string
	if err == nil {
		w.answerTimer = time.AfterFunc(answerDeadline, func() { w.sfu.endSub(w) })
		sdp = w.pc.LocalDescription().SDP
		if w.sfu.Announce != nil {
			sdp = addCandidates(sdp, w.sfu.Announce())
		}
	}
	w.mu.Unlock()
	if err != nil {
		log.Printf("screen: renegotiate %s: %v", short(w.token), err)
		w.sfu.endSub(w)
		return
	}
	w.sfu.send(w.token, "voice.screen.offer", map[string]any{"sdp": sdp})
}

// withVideoBitrate adds "b=AS" (kbps) and "b=TIAS" (bps) to video sections so senders stay under the
// cap, and libwebrtc's start/min bitrate hints for VP8: without them the encoder starts at 300 kbps
// and needs many seconds to reach a sharp 1080p picture.
func withVideoBitrate(sdp string, kbps int) string {
	lines := strings.Split(sdp, "\r\n")
	out := make([]string, 0, len(lines)+6)
	inVideo := false
	pt := ""
	start, min := kbps*6/10, kbps/8
	if min > 1000 {
		min = 1000
	}
	hints := "x-google-start-bitrate=" + strconv.Itoa(start) + ";x-google-min-bitrate=" + strconv.Itoa(min) + ";x-google-max-bitrate=" + strconv.Itoa(kbps)
	for _, l := range lines {
		if strings.HasPrefix(l, "m=") {
			inVideo = strings.HasPrefix(l, "m=video")
		}
		if inVideo && strings.HasPrefix(l, "b=") {
			continue
		}
		if inVideo && pt != "" && strings.HasPrefix(l, "a=fmtp:"+pt+" ") {
			out = append(out, l+";"+hints)
			pt = ""
			continue
		}
		if inVideo && pt != "" && !strings.HasPrefix(l, "a=rtcp-fb:"+pt) {
			out = append(out, "a=fmtp:"+pt+" "+hints) // the VP8 entry had no fmtp line
			pt = ""
		}
		out = append(out, l)
		if inVideo && strings.HasPrefix(l, "c=") {
			out = append(out, "b=AS:"+strconv.Itoa(kbps), "b=TIAS:"+strconv.Itoa(kbps*1000))
		}
		if inVideo && strings.HasPrefix(l, "a=rtpmap:") && strings.Contains(l, " VP8/90000") {
			pt = strings.Fields(strings.TrimPrefix(l, "a=rtpmap:"))[0]
		}
	}
	return strings.Join(out, "\r\n")
}
