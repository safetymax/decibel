package app

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"decibel/internal/perm"
	"decibel/internal/voice"
)

func voiceEnv(t *testing.T) (*env, int64) {
	e := newEnv(t)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.app.EnableVoice(voice.Options{UDPConn: conn, Loopback: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.app.Voice.Close(); conn.Close() })
	r := mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "voice", "name": "Lounge", "user_limit": 2, "bitrate_kbps": 64}))
	var c struct{ Channel struct{ ID int64 } }
	json.Unmarshal(r, &c)
	return e, c.Channel.ID
}

func TestVoiceJoinOfferAndUpdate(t *testing.T) {
	e, ch := voiceEnv(t)
	b := e.join(2)
	r := mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	var j struct {
		SDP     string `json:"sdp"`
		Bitrate int    `json:"bitrate_kbps"`
	}
	json.Unmarshal(r, &j)
	if !strings.Contains(j.SDP, "maxaveragebitrate=64000") || j.Bitrate != 64 {
		t.Fatalf("offer not capped: %d", j.Bitrate)
	}
	u, ok := e.owner.Next("voice.update", 2*time.Second)
	if !ok || !strings.Contains(string(u), tok(b)) {
		t.Fatalf("no voice.update for the owner: %s", u)
	}
	// Welcome of a new session lists the participant.
	c := e.join(3)
	if !strings.Contains(string(c.Welcome), `"voice":{"`) || !strings.Contains(string(c.Welcome), tok(b)) {
		t.Fatal("welcome lacks voice participants")
	}
	// Text channels are not voice channels.
	_, er := b.Request("voice.join", map[string]any{"channel_id": e.firstChannel()})
	wantErr(t, er, "not_found")
}

func TestVoiceLimitPermsAndTimeout(t *testing.T) {
	e, ch := voiceEnv(t)
	b, c, d := e.join(2), e.join(3), e.join(4)
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(c.Request("voice.join", map[string]any{"channel_id": ch}))
	_, er := d.Request("voice.join", map[string]any{"channel_id": ch})
	wantErr(t, er, "full")
	mustT(t)(e.owner.Request("voice.join", map[string]any{"channel_id": ch})) // owner (MOVE_MEMBERS) may exceed the limit

	// @everyone loses CONNECT in this channel: members are dropped and can't rejoin.
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": u64(perm.CONNECT)}))
	if e.app.Voice.Channel(tok(b)) != 0 {
		t.Fatal("member kept voice after losing CONNECT")
	}
	if e.app.Voice.Channel(tok(e.owner)) != ch {
		t.Fatal("owner dropped")
	}
	_, er = d.Request("voice.join", map[string]any{"channel_id": ch})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": "0"}))

	// Timeout removes from voice and blocks joining.
	mustT(t)(d.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(e.owner.Request("mod.timeout", map[string]any{"token": tok(d), "seconds": 60}))
	if e.app.Voice.Channel(tok(d)) != 0 {
		t.Fatal("timed-out member still in voice")
	}
	_, er = d.Request("voice.join", map[string]any{"channel_id": ch})
	if er == nil {
		t.Fatal("timed-out member joined voice")
	}
}

func TestVoiceModeration(t *testing.T) {
	e, ch := voiceEnv(t)
	b, c := e.join(2), e.join(3)
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	// A plain member can't server-mute.
	_, er := c.Request("voice.mod", map[string]any{"token": tok(b), "action": "mute"})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("voice.mod", map[string]any{"token": tok(b), "action": "mute"}))
	if ps := e.app.Voice.Participants(ch); len(ps) != 1 || !ps[0].ServerMuted {
		t.Fatalf("not server-muted: %+v", ps)
	}
	// Move to a second voice channel: b gets voice.move and is out of the first.
	r := mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "voice", "name": "Quiet"}))
	var nc struct{ Channel struct{ ID int64 } }
	json.Unmarshal(r, &nc)
	mustT(t)(e.owner.Request("voice.mod", map[string]any{"token": tok(b), "action": "move", "channel_id": nc.Channel.ID}))
	if _, ok := b.Next("voice.move", 2*time.Second); !ok {
		t.Fatal("no voice.move")
	}
	if e.app.Voice.Channel(tok(b)) != 0 {
		t.Fatal("still in the old channel")
	}
	// Self state and leave.
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": nc.Channel.ID}))
	mustT(t)(b.Request("voice.self", map[string]any{"muted": true}))
	if ps := e.app.Voice.Participants(nc.Channel.ID); !ps[0].Muted {
		t.Fatal("self mute not applied")
	}
	mustT(t)(b.Request("voice.leave", nil))
	if e.app.Voice.Count(nc.Channel.ID) != 0 {
		t.Fatal("leave failed")
	}
	// Kick ends voice.
	mustT(t)(c.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(e.owner.Request("mod.kick", map[string]any{"token": tok(c)}))
	if e.app.Voice.Channel(tok(c)) != 0 {
		t.Fatal("kicked member still in voice")
	}
}

func TestVoiceGraceOnDisconnect(t *testing.T) {
	e, ch := voiceEnv(t)
	b := e.join(2)
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	b.Close()
	time.Sleep(200 * time.Millisecond)
	if e.app.Voice.Channel(tok(b)) != ch {
		t.Fatal("dropped at once instead of after the grace period")
	}
	if st := e.app.Voice.Stats(); len(st) != 1 || !st[0].Orphaned {
		t.Fatalf("not orphaned: %+v", st)
	}
}

func TestVoiceOff(t *testing.T) {
	e := newEnv(t)
	_, er := e.owner.Request("voice.join", map[string]any{"channel_id": 1})
	wantErr(t, er, "voice_off")
}

// Each client reports its own rough connection quality; the room sees only the bucket.
func TestVoiceNetQuality(t *testing.T) {
	e, ch := voiceEnv(t)
	b := e.join(2)
	_, er := b.Request("voice.net", map[string]any{"net": "weak"})
	wantErr(t, er, "not_in_voice")
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	e.owner.Next("voice.update", 2*time.Second)
	mustT(t)(b.Request("voice.net", map[string]any{"net": "weak"}))
	u, ok := e.owner.Next("voice.update", 2*time.Second)
	if !ok || !strings.Contains(string(u), `"net":"weak"`) {
		t.Fatalf("room didn't get the weak connection: %s", u)
	}
	mustT(t)(b.Request("voice.net", map[string]any{"net": "good"}))
	u, ok = e.owner.Next("voice.update", 2*time.Second)
	if !ok || strings.Contains(string(u), `"net"`) {
		t.Fatalf("good connection should clear the mark: %s", u)
	}
	_, er = b.Request("voice.net", map[string]any{"net": "42 ms"})
	wantErr(t, er, "bad_request")
}
