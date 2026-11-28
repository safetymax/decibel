package app

import (
	"encoding/json"
	"strings"
	"testing"

	"decibel/internal/perm"
)

func TestScreenShareRules(t *testing.T) {
	e, ch := voiceEnv(t)
	b, c := e.join(2), e.join(3)
	_, er := b.Request("voice.screen.start", map[string]any{"quality": "1080p30"})
	wantErr(t, er, "not_in_voice")
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(c.Request("voice.join", map[string]any{"channel_id": ch}))
	_, er = b.Request("voice.screen.start", map[string]any{"quality": "8k"})
	wantErr(t, er, "bad_request")
	var r struct {
		SDP     string `json:"sdp"`
		MaxKbps int    `json:"max_kbps"`
	}
	json.Unmarshal(mustT(t)(b.Request("voice.screen.start", map[string]any{"quality": "1080p30"})), &r)
	if !strings.Contains(r.SDP, "m=video") || !strings.Contains(r.SDP, "b=AS:8000") || r.MaxKbps != 8000 {
		t.Fatalf("offer: %d %q", r.MaxKbps, r.SDP)
	}
	if !strings.Contains(string(c.Welcome), `"screen_share":true`) {
		t.Fatal("welcome lacks the screen_share flag")
	}
	// Participants show who shares.
	found := false
	for _, p := range e.app.Voice.Participants(ch) {
		found = found || (p.Token == tok(b) && p.Sharing && p.ShareQuality == "1080p30")
	}
	if !found {
		t.Fatal("participant not marked as sharing")
	}
	// Only one stream per channel when the host says so.
	mustT(t)(e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"voice": map[string]any{"max_streams": 1}}}))
	_, er = c.Request("voice.screen.start", map[string]any{"quality": "720p30"})
	wantErr(t, er, "full")
	// Nobody can watch someone who doesn't share.
	_, er = b.Request("voice.screen.watch", map[string]any{"token": tok(c)})
	wantErr(t, er, "not_sharing")
	// Losing STREAM stops the share.
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": u64(perm.STREAM)}))
	for _, p := range e.app.Voice.Participants(ch) {
		if p.Sharing {
			t.Fatal("share kept after STREAM was denied")
		}
	}
	_, er = b.Request("voice.screen.start", map[string]any{"quality": "720p30"})
	wantErr(t, er, "forbidden")
	// The host can turn screen sharing off.
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": ch, "role_id": 0, "allow": "0", "deny": "0"}))
	mustT(t)(e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"voice": map[string]any{"screen_share": false}}}))
	_, er = b.Request("voice.screen.start", map[string]any{"quality": "720p30"})
	wantErr(t, er, "screen_off")
}
