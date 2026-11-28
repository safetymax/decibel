// Package voice is the server's voice relay (SFU): every participant has one
// WebRTC connection to the server, and the server forwards each speaker's Opus
// packets to everyone else in the same voice channel. Nothing is mixed or
// decoded. The server is always the offerer: it sends a new offer to a client
// whenever the set of people in that client's channel changes.
package voice

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/interceptor"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

const (
	audioLevelURI = "urn:ietf:params:rtp-hdrext:ssrc-audio-level"
	// OpusFmtp is what the server asks senders for: stereo allowed, in-band FEC, DTX, up to 510 kbps.
	OpusFmtp = "minptime=10;useinbandfec=1;stereo=1;sprop-stereo=1;usedtx=1;maxaveragebitrate=510000"
	// speakingLevel: RTP audio level is -dBov (0 loud .. 127 silent). Below this counts as speech.
	speakingLevel = 55
	// silentOpusBytes: Opus packets this small hold silence (used when a sender sends no audio levels).
	silentOpusBytes = 12
	speakingHold  = 350 * time.Millisecond
	// Grace is how long a participant stays after their chat connection drops.
	Grace          = 15 * time.Second
	answerDeadline = 15 * time.Second
)

// Sink delivers events to the participant's chat connection.
type Sink interface{ Send(t string, d any) }

// Participant is the public state of one person in a voice channel.
type Participant struct {
	Token          string `json:"token"`
	Muted          bool   `json:"muted"`
	Deafened       bool   `json:"deafened"`
	ServerMuted    bool   `json:"server_muted"`
	ServerDeafened bool   `json:"server_deafened"`
	Speaking       bool   `json:"speaking"`
	JoinedAt       int64  `json:"joined_at"`
	Sharing        bool   `json:"sharing,omitempty"`
	ShareQuality   string `json:"share_quality,omitempty"`
	ShareAudio     bool   `json:"share_audio,omitempty"`
	// Stage channels: Listener = in the audience (never heard, enforced here); Hand = asked to speak.
	Listener bool `json:"listener,omitempty"`
	Hand     bool `json:"hand,omitempty"`
	// Clips (docs/research/2026-11-26-clips-design.md): ShareClips = the sharer lets watchers save clips of
	// this share; VoiceClips = this person's voice may be in others' voice clips. Both off by default.
	ShareClips bool `json:"share_clips,omitempty"`
	VoiceClips bool `json:"voice_clips,omitempty"`
	// Net is the participant's own rough connection quality ("weak" or "bad"; empty = fine), reported by
	// their client so others know why someone cuts out. Only the bucket, never the numbers.
	Net string `json:"net,omitempty"`
	// Card: a bot's message (e.g. the music bot's now playing) that clients pin in the voice room.
	Card int64 `json:"card,omitempty"`
}

// Stats is a debug snapshot of one participant's connection.
type Stats struct {
	Token       string `json:"token"`
	Channel     int64  `json:"channel_id"`
	State       string `json:"state"`
	PacketsIn   uint64 `json:"packets_in"`
	BytesIn     uint64 `json:"bytes_in"`
	PacketsOut  uint64 `json:"packets_out"`
	Negotiating bool   `json:"negotiating"`
	Orphaned    bool   `json:"orphaned"`
	Level       int    `json:"level"`
}

// Options configure the relay's network side.
type Options struct {
	// Listen is the host:port the chat server listens on; voice uses UDP on the same address.
	Listen string
	// Announce are extra IPs to offer as host candidates (public / router-mapped address).
	Announce []string
	// Loopback includes 127.0.0.1 candidates (dev and tests).
	Loopback bool
	// UDPConn, when set, is used instead of binding Listen (tests).
	UDPConn net.PacketConn
}

type SFU struct {
	api   *webrtc.API
	vapi  *webrtc.API // screen share (video + interceptors), same UDP port
	muxes []io.Closer

	mu    sync.Mutex
	rooms map[int64]map[string]*peer // channel -> token -> peer
	peers map[string]*peer           // token -> peer (one voice connection per account)
	pubs  map[string]*pub            // token -> their screen upload
	subs  map[string]*sub            // token -> the streams they watch

	// OnChange is called (without locks held) when a channel's participant list changes.
	OnChange func(channelID int64)
	// OnSpeaking is called when someone starts or stops speaking.
	OnSpeaking func(channelID int64, token string, speaking bool)
	// OnLeave is called after a participant left for any reason (reason: left, replaced, grace, failed, moved, kicked).
	OnLeave func(channelID int64, token string, sink Sink, reason string)
	// Bitrate returns the channel's maximum bitrate in kbps (0 = default).
	Bitrate func(channelID int64) int
	// Announce returns extra IPs to offer as candidates (public or router-mapped address), read at every offer.
	Announce func() []string
	// ShareKbps returns the cap for one screen share in kbps (0 = 8000).
	ShareKbps func() int

	stop chan struct{}
}

type outTrack struct {
	track  *webrtc.TrackLocalStaticRTP
	sender *webrtc.RTPSender
	// receiver reports from this listener about this person's audio: proof it actually arrives
	reports, lost, highest atomic.Int64
	// screen share sound for this watcher (nil when the share has none or the watcher's app can't play it)
	audio       *webrtc.TrackLocalStaticRTP
	audioSender *webrtc.RTPSender
}

type peer struct {
	sfu     *SFU
	token   string
	channel int64
	pc      *webrtc.PeerConnection
	sink    Sink

	mu          sync.Mutex
	state       Participant
	out         map[string]*outTrack // sender token -> our copy of their audio
	negotiating bool
	pending     bool
	answerTimer *time.Timer
	orphan      *time.Timer
	closed      bool

	targets   atomic.Pointer[[]*webrtc.TrackLocalStaticRTP]
	lastVoice atomic.Int64 // unix nanos of the last packet that carried speech
	level     atomic.Int32
	pktIn     atomic.Uint64
	bytesIn   atomic.Uint64
	pktOut    atomic.Uint64
	dropIn    atomic.Uint64 // packets over the ingress limit (debug)
}

// New creates the relay and binds its UDP port.
func New(o Options) (*SFU, error) {
	me := &webrtc.MediaEngine{}
	if err := me.RegisterCodec(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: OpusFmtp},
		PayloadType:        111,
	}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	if err := me.RegisterHeaderExtension(webrtc.RTPHeaderExtensionCapability{URI: audioLevelURI}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	se := webrtc.SettingEngine{}
	se.SetFireOnTrackBeforeFirstRTP(true)
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})
	if o.Loopback {
		se.SetIncludeLoopbackCandidate(true)
	}
	s := &SFU{rooms: map[int64]map[string]*peer{}, peers: map[string]*peer{}, pubs: map[string]*pub{}, subs: map[string]*sub{}, stop: make(chan struct{})}
	switch {
	case o.UDPConn != nil:
		se.SetICEUDPMux(webrtc.NewICEUDPMux(nil, o.UDPConn))
	default:
		host, portS, err := net.SplitHostPort(o.Listen)
		if err != nil {
			return nil, err
		}
		port, _ := strconv.Atoi(portS)
		if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() {
			conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: port})
			if err != nil {
				return nil, fmt.Errorf("voice: udp %s: %w", o.Listen, err)
			}
			s.muxes = append(s.muxes, conn)
			se.SetICEUDPMux(webrtc.NewICEUDPMux(nil, conn))
		} else {
			opts := []ice.UDPMuxFromPortOption{}
			if o.Loopback {
				opts = append(opts, ice.UDPMuxFromPortWithLoopback())
			}
			mux, err := ice.NewMultiUDPMuxFromPort(port, opts...)
			if err != nil {
				return nil, fmt.Errorf("voice: udp port %d: %w", port, err)
			}
			s.muxes = append(s.muxes, mux)
			se.SetICEUDPMux(mux)
		}
	}
	s.api = webrtc.NewAPI(webrtc.WithMediaEngine(me), webrtc.WithSettingEngine(se))
	vme := &webrtc.MediaEngine{}
	fb := []webrtc.RTCPFeedback{{Type: "goog-remb"}, {Type: "ccm", Parameter: "fir"}, {Type: "nack"}, {Type: "nack", Parameter: "pli"}, {Type: "transport-cc"}}
	if err := vme.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000, RTCPFeedback: fb}, PayloadType: 96}, webrtc.RTPCodecTypeVideo); err != nil {
		s.closeMuxes()
		return nil, err
	}
	// screen share sound (opt-in per share and per watcher): stereo Opus next to the video
	if err := vme.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: shareOpus, PayloadType: 111}, webrtc.RTPCodecTypeAudio); err != nil {
		s.closeMuxes()
		return nil, err
	}
	ir := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(vme, ir); err != nil {
		s.closeMuxes()
		return nil, err
	}
	s.vapi = webrtc.NewAPI(webrtc.WithMediaEngine(vme), webrtc.WithSettingEngine(se), webrtc.WithInterceptorRegistry(ir))
	go s.speakingLoop()
	return s, nil
}

// Close ends every voice connection and releases the UDP port.
func (s *SFU) Close() {
	select {
	case <-s.stop:
		return
	default:
		close(s.stop)
	}
	s.mu.Lock()
	ps := make([]*peer, 0, len(s.peers))
	for _, p := range s.peers {
		ps = append(ps, p)
	}
	s.mu.Unlock()
	for _, p := range ps {
		s.Leave(p.token, "left")
	}
	s.closeMuxes()
}

func (s *SFU) closeMuxes() {
	for _, m := range s.muxes {
		m.Close()
	}
}

var bitrateRE = regexp.MustCompile(`maxaveragebitrate=\d+`)

// withBitrate caps the Opus bitrate the client may send in this channel.
func (s *SFU) withBitrate(channel int64, sdp string) string {
	kbps := 0
	if s.Bitrate != nil {
		kbps = s.Bitrate(channel)
	}
	if kbps <= 0 || kbps > 510 {
		return sdp
	}
	return bitrateRE.ReplaceAllString(sdp, "maxaveragebitrate="+strconv.Itoa(kbps*1000))
}

// Join puts token into a voice channel and returns the server's offer. An
// existing voice connection of the same account (any channel) is replaced.
func (s *SFU) Join(channel int64, token string, sink Sink, muted, deafened bool) (string, error) {
	pc, err := s.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return "", err
	}
	if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		pc.Close()
		return "", err
	}
	p := &peer{sfu: s, token: token, channel: channel, pc: pc, sink: sink, out: map[string]*outTrack{},
		state: Participant{Token: token, Muted: muted, Deafened: deafened, JoinedAt: time.Now().UnixMilli()}}
	pc.OnTrack(func(t *webrtc.TrackRemote, r *webrtc.RTPReceiver) { go p.forward(t, r) })
	pc.OnConnectionStateChange(func(st webrtc.PeerConnectionState) {
		log.Printf("voice: %s ch %d connection %s", short(token), channel, st)
		if st == webrtc.PeerConnectionStateFailed {
			s.leavePeer(p, "failed")
		}
	})

	if old := s.peer(token); old != nil {
		s.leavePeer(old, "replaced")
	}
	log.Printf("voice: %s joined ch %d (muted %v, deafened %v)", short(token), channel, muted, deafened)

	s.mu.Lock()
	room := s.rooms[channel]
	if room == nil {
		room = map[string]*peer{}
		s.rooms[channel] = room
	}
	others := make([]*peer, 0, len(room))
	for _, o := range room {
		others = append(others, o)
	}
	room[token] = p
	s.peers[token] = p
	s.mu.Unlock()

	for _, o := range others {
		if err := p.addOut(o.token); err != nil {
			log.Printf("voice: add track: %v", err)
		}
		if err := o.addOut(token); err != nil {
			log.Printf("voice: add track: %v", err)
		}
	}
	p.mu.Lock()
	p.negotiating = true
	offer, err := p.offerLocked()
	p.mu.Unlock()
	if err != nil {
		s.leavePeer(p, "failed")
		return "", err
	}
	s.rebuild(channel)
	for _, o := range others {
		o.renegotiate()
	}
	s.changed(channel)
	return offer, nil
}

func (s *SFU) peer(token string) *peer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peers[token]
}

// Answer applies the client's answer to the latest offer.
func (s *SFU) Answer(token, sdp string) error {
	p := s.peer(token)
	if p == nil {
		return errors.New("not in voice")
	}
	p.mu.Lock()
	if !p.negotiating {
		p.mu.Unlock()
		log.Printf("voice: %s answer ignored: no offer pending", short(token))
		return errors.New("no offer pending")
	}
	err := p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp})
	sending := 0
	for _, t := range p.pc.GetTransceivers() {
		if t.Sender() != nil && t.Sender().Track() != nil && t.Direction() == webrtc.RTPTransceiverDirectionSendonly || t.Direction() == webrtc.RTPTransceiverDirectionSendrecv {
			sending++
		}
	}
	log.Printf("voice: %s answered (err=%v, %d outgoing streams, %d others' tracks)", short(token), err, sending, len(p.out))
	if p.answerTimer != nil {
		p.answerTimer.Stop()
		p.answerTimer = nil
	}
	p.negotiating = false
	again := p.pending
	p.pending = false
	p.mu.Unlock()
	if err != nil {
		s.leavePeer(p, "failed")
		return err
	}
	if again {
		p.renegotiate()
	}
	return nil
}

// Leave removes token from voice.
func (s *SFU) Leave(token, reason string) {
	if p := s.peer(token); p != nil {
		s.leavePeer(p, reason)
	}
}

func (s *SFU) leavePeer(p *peer, reason string) {
	s.mu.Lock()
	if s.peers[p.token] != p {
		s.mu.Unlock()
		return
	}
	delete(s.peers, p.token)
	log.Printf("voice: %s left ch %d (%s, %d packets in, %d out, %d over the limit)", short(p.token), p.channel, reason, p.pktIn.Load(), p.pktOut.Load(), p.dropIn.Load())
	p.mu.Lock()
	for from, o := range p.out { // what this person's app said it received from each other person
		log.Printf("voice:   %s heard %s: %d receiver reports, last seq %d, lost %d", short(p.token), short(from), o.reports.Load(), o.highest.Load(), o.lost.Load())
	}
	p.mu.Unlock()
	room := s.rooms[p.channel]
	delete(room, p.token)
	others := make([]*peer, 0, len(room))
	for _, o := range room {
		others = append(others, o)
	}
	if len(room) == 0 {
		delete(s.rooms, p.channel)
	}
	s.mu.Unlock()

	p.mu.Lock()
	p.closed = true
	sink := p.sink
	if p.orphan != nil {
		p.orphan.Stop()
	}
	if p.answerTimer != nil {
		p.answerTimer.Stop()
	}
	p.mu.Unlock()
	go p.pc.Close()
	s.screenLeave(p.token)
	for _, o := range others {
		o.removeOut(p.token)
	}
	s.rebuild(p.channel)
	for _, o := range others {
		o.renegotiate()
	}
	if s.OnLeave != nil {
		s.OnLeave(p.channel, p.token, sink, reason)
	}
	s.changed(p.channel)
}

// Orphan starts the grace period after the participant's chat connection dropped.
// sink must be the connection that joined; a newer connection keeps the participant.
func (s *SFU) Orphan(token string, sink Sink) {
	p := s.peer(token)
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sink != sink || p.orphan != nil {
		return
	}
	p.orphan = time.AfterFunc(Grace, func() { s.leavePeer(p, "grace") })
}

// Adopt moves the participant's events to a new chat connection (reconnect within the grace period).
func (s *SFU) Adopt(token string, sink Sink) bool {
	p := s.peer(token)
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.orphan == nil {
		return false
	}
	p.orphan.Stop()
	p.orphan = nil
	p.sink = sink
	return true
}

// SetSelf updates the participant's own mute/deafen flags.
func (s *SFU) SetSelf(token string, muted, deafened bool) error {
	log.Printf("voice: %s self muted %v, deafened %v", short(token), muted, deafened)
	return s.update(token, func(st *Participant) { st.Muted, st.Deafened = muted, deafened })
}

// SetNet records the participant's self-reported connection quality: "", "weak" or "bad".
func (s *SFU) SetNet(token, net string) error {
	return s.update(token, func(st *Participant) { st.Net = net })
}

// SetStage sets a stage participant's role: listener (audience, never heard) and/or raised hand.
func (s *SFU) SetStage(token string, listener, hand *bool) error {
	return s.update(token, func(st *Participant) {
		if listener != nil {
			st.Listener = *listener
			if !*listener {
				st.Hand = false
			}
		}
		if hand != nil {
			st.Hand = *hand && st.Listener
		}
	})
}

// SetClips sets the clip consent flags (nil = unchanged).
func (s *SFU) SetClips(token string, share, voiceClips *bool) error {
	return s.update(token, func(st *Participant) {
		if share != nil {
			st.ShareClips = *share && st.Sharing
		}
		if voiceClips != nil {
			st.VoiceClips = *voiceClips
		}
	})
}

// SetCard pins one of the participant's messages in the room (0 = none).
func (s *SFU) SetCard(token string, messageID int64) error {
	return s.update(token, func(st *Participant) { st.Card = messageID })
}

// SetServer updates the moderator-set flags (enforced here: muted audio is dropped, deafened people get nothing).
func (s *SFU) SetServer(token string, muted, deafened *bool) error {
	return s.update(token, func(st *Participant) {
		if muted != nil {
			st.ServerMuted = *muted
		}
		if deafened != nil {
			st.ServerDeafened = *deafened
		}
	})
}

func (s *SFU) update(token string, fn func(*Participant)) error {
	p := s.peer(token)
	if p == nil {
		return errors.New("not in voice")
	}
	p.mu.Lock()
	fn(&p.state)
	if p.state.ServerMuted || p.state.Muted || p.state.Listener {
		p.state.Speaking = false
	}
	p.mu.Unlock()
	s.rebuild(p.channel)
	s.changed(p.channel)
	return nil
}

// Channel returns the voice channel token is in (0 = none).
func (s *SFU) Channel(token string) int64 {
	if p := s.peer(token); p != nil {
		return p.channel
	}
	return 0
}

// Participants returns one channel's participants, sorted by join time.
func (s *SFU) Participants(channel int64) []Participant {
	s.mu.Lock()
	ps := make([]*peer, 0, len(s.rooms[channel]))
	for _, p := range s.rooms[channel] {
		ps = append(ps, p)
	}
	s.mu.Unlock()
	out := make([]Participant, 0, len(ps))
	for _, p := range ps {
		p.mu.Lock()
		out = append(out, p.state)
		p.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].JoinedAt != out[j].JoinedAt {
			return out[i].JoinedAt < out[j].JoinedAt
		}
		return out[i].Token < out[j].Token
	})
	return out
}

// All returns every non-empty channel's participants.
func (s *SFU) All() map[int64][]Participant {
	s.mu.Lock()
	ids := make([]int64, 0, len(s.rooms))
	for id := range s.rooms {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	out := map[int64][]Participant{}
	for _, id := range ids {
		if ps := s.Participants(id); len(ps) > 0 {
			out[id] = ps
		}
	}
	return out
}

// Count returns how many people are in a channel.
func (s *SFU) Count(channel int64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.rooms[channel])
}

// Stats returns a debug snapshot of every voice connection.
func (s *SFU) Stats() []Stats {
	s.mu.Lock()
	ps := make([]*peer, 0, len(s.peers))
	for _, p := range s.peers {
		ps = append(ps, p)
	}
	s.mu.Unlock()
	out := make([]Stats, 0, len(ps))
	for _, p := range ps {
		p.mu.Lock()
		st := Stats{Token: p.token, Channel: p.channel, State: p.pc.ConnectionState().String(), Negotiating: p.negotiating, Orphaned: p.orphan != nil}
		p.mu.Unlock()
		st.PacketsIn, st.BytesIn, st.PacketsOut, st.Level = p.pktIn.Load(), p.bytesIn.Load(), p.pktOut.Load(), int(p.level.Load())
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Token < out[j].Token })
	return out
}

func (s *SFU) changed(channel int64) {
	if s.OnChange != nil {
		s.OnChange(channel)
	}
}

// rebuild recomputes who receives whose audio in a channel.
func (s *SFU) rebuild(channel int64) {
	s.mu.Lock()
	room := s.rooms[channel]
	ps := make([]*peer, 0, len(room))
	for _, p := range room {
		ps = append(ps, p)
	}
	s.mu.Unlock()
	type flags struct{ silenced, deaf bool }
	fl := map[*peer]flags{}
	for _, p := range ps {
		p.mu.Lock()
		fl[p] = flags{p.state.ServerMuted || p.state.Listener, p.state.Deafened || p.state.ServerDeafened}
		p.mu.Unlock()
	}
	for _, src := range ps {
		ts := []*webrtc.TrackLocalStaticRTP{}
		if !fl[src].silenced {
			for _, dst := range ps {
				if dst == src || fl[dst].deaf {
					continue
				}
				dst.mu.Lock()
				if o := dst.out[src.token]; o != nil {
					ts = append(ts, o.track)
				}
				dst.mu.Unlock()
			}
		}
		src.targets.Store(&ts)
	}
}

// ---- peer ----

func (p *peer) addOut(from string) error {
	t, err := webrtc.NewTrackLocalStaticRTP(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: OpusFmtp}, "a-"+from, from)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	snd, err := p.pc.AddTrack(t)
	if err != nil {
		return err
	}
	o := &outTrack{track: t, sender: snd}
	go o.readReports()
	p.out[from] = o
	return nil
}

// readReports reads the listener's RTCP for this track and keeps its receiver reports (debug: who really hears whom).
func (o *outTrack) readReports() {
	for {
		pkts, _, err := o.sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, pk := range pkts {
			if rr, ok := pk.(*rtcp.ReceiverReport); ok {
				for _, r := range rr.Reports {
					o.reports.Add(1)
					o.lost.Store(int64(r.TotalLost))
					o.highest.Store(int64(r.LastSequenceNumber))
				}
			}
		}
	}
}

func (p *peer) removeOut(from string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o := p.out[from]; o != nil {
		if !p.closed {
			p.pc.RemoveTrack(o.sender)
		}
		delete(p.out, from)
	}
}

func drainRTCP(s *webrtc.RTPSender) {
	b := make([]byte, 1500)
	for {
		if _, _, err := s.Read(b); err != nil {
			return
		}
	}
}

// offerLocked creates and sends nothing; it returns the offer SDP (p.mu held).
func (p *peer) offerLocked() (string, error) {
	offer, err := p.pc.CreateOffer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(p.pc)
	if err := p.pc.SetLocalDescription(offer); err != nil {
		return "", err
	}
	select {
	case <-gathered:
	case <-time.After(3 * time.Second):
	}
	p.answerTimer = time.AfterFunc(answerDeadline, func() { p.sfu.leavePeer(p, "failed") })
	sdp := p.sfu.withBitrate(p.channel, p.pc.LocalDescription().SDP)
	if p.sfu.Announce != nil {
		sdp = addCandidates(sdp, p.sfu.Announce())
	}
	return sdp, nil
}

// renegotiate sends a fresh offer, or queues one if an offer is still unanswered.
func (p *peer) renegotiate() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	if p.negotiating {
		p.pending = true
		p.mu.Unlock()
		return
	}
	p.negotiating = true
	sdp, err := p.offerLocked()
	sink := p.sink
	p.mu.Unlock()
	if err != nil {
		log.Printf("voice: renegotiate %s: %v", p.token, err)
		p.sfu.leavePeer(p, "failed")
		return
	}
	sink.Send("voice.offer", map[string]any{"channel_id": p.channel, "sdp": sdp})
}

// forward copies the participant's audio to everyone who should hear it.
func (p *peer) forward(t *webrtc.TrackRemote, r *webrtc.RTPReceiver) {
	var levelID uint8
	for _, e := range r.GetParameters().HeaderExtensions {
		if e.URI == audioLevelURI {
			levelID = uint8(e.ID)
		}
	}
	go func() {
		b := make([]byte, 1500)
		for {
			if _, _, err := r.Read(b); err != nil {
				return
			}
		}
	}()
	buf := make([]byte, 1500)
	var pkt rtp.Packet
	limit := newBucket(AudioBytesPerSec, audioBurst, &p.dropIn)
	for {
		n, _, err := t.Read(buf)
		if err != nil {
			return
		}
		p.pktIn.Add(1)
		p.bytesIn.Add(uint64(n))
		if !limit.allow(n) {
			continue
		}
		if err := pkt.Unmarshal(buf[:n]); err != nil {
			continue
		}
		var ext []byte
		if levelID != 0 {
			ext = pkt.GetExtension(levelID)
		}
		if len(ext) > 0 {
			lvl := int32(ext[0] & 0x7f)
			p.level.Store(lvl)
			if lvl < speakingLevel {
				p.lastVoice.Store(time.Now().UnixNano())
			}
		} else if len(pkt.Payload) > silentOpusBytes {
			// Senders without audio levels (bots: the music bot streams Opus as-is) count as speaking
			// while their packets carry sound; Opus silence (DTX/comfort noise) is a few bytes.
			p.lastVoice.Store(time.Now().UnixNano())
		}
		ts := p.targets.Load()
		if ts == nil {
			continue
		}
		for _, dst := range *ts {
			if err := dst.WriteRTP(&pkt); err == nil {
				p.pktOut.Add(1)
			}
		}
	}
}

// speakingLoop turns audio levels into speaking on/off events (steady, no flicker: 350 ms hold).
func (s *SFU) speakingLoop() {
	tk := time.NewTicker(100 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-tk.C:
		}
		s.mu.Lock()
		ps := make([]*peer, 0, len(s.peers))
		for _, p := range s.peers {
			ps = append(ps, p)
		}
		s.mu.Unlock()
		now := time.Now()
		for _, p := range ps {
			talking := now.Sub(time.Unix(0, p.lastVoice.Load())) < speakingHold
			p.mu.Lock()
			if p.state.Muted || p.state.ServerMuted || p.state.Listener {
				talking = false
			}
			changed := p.state.Speaking != talking
			p.state.Speaking = talking
			ch := p.channel
			p.mu.Unlock()
			if changed && s.OnSpeaking != nil {
				s.OnSpeaking(ch, p.token, talking)
			}
		}
	}
}

// addCandidates copies each UDP host candidate for every extra IP (the relay's UDP mux
// accepts checks on any address that reaches it, so the port stays the same).
func addCandidates(sdp string, ips []string) string {
	if len(ips) == 0 {
		return sdp
	}
	lines := strings.Split(sdp, "\r\n")
	out := make([]string, 0, len(lines)+len(ips))
	n := 0
	for _, l := range lines {
		out = append(out, l)
		f := strings.Fields(strings.TrimPrefix(l, "a=candidate:"))
		if !strings.HasPrefix(l, "a=candidate:") || len(f) < 8 || !strings.EqualFold(f[2], "udp") || f[7] != "host" {
			continue
		}
		prio, _ := strconv.ParseUint(f[3], 10, 32)
		for _, ip := range ips {
			if net.ParseIP(ip) == nil || ip == f[4] || strings.Contains(ip, ":") != strings.Contains(f[4], ":") {
				continue
			}
			n++
			out = append(out, fmt.Sprintf("a=candidate:%d%d %s udp %d %s %s typ host", 9000, n, f[1], max(prio, 2)-1, ip, f[5]))
		}
	}
	return strings.Join(out, "\r\n")
}

// short shortens an account token for logs.
func short(t string) string {
	if len(t) > 12 {
		return t[:12]
	}
	return t
}
