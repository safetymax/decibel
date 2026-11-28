package app

import (
	"strings"
	"testing"
	"time"
)

// Clip consent: voice.clips sets the flag; clip.saved for a screen needs a share that allows clips;
// the room gets a note.
func TestClips(t *testing.T) {
	e, ch := voiceEnv(t)
	b := e.join(2)
	mustT(t)(e.owner.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	_, er := e.owner.Request("clip.saved", map[string]any{"kind": "screen", "of": tok(b)})
	wantErr(t, er, "forbidden") // b isn't sharing (and didn't allow clips)
	mustT(t)(b.Request("voice.clips", map[string]any{"allow": true}))
	ok := false
	for _, p := range e.app.Voice.Participants(ch) {
		if p.Token == tok(b) && p.VoiceClips {
			ok = true
		}
	}
	if !ok {
		t.Fatal("voice clip consent not set")
	}
	mustT(t)(e.owner.Request("clip.saved", map[string]any{"kind": "voice"}))
	for i := 0; i < 20; i++ {
		u, got := b.Next("clip.saved", 2*time.Second)
		if !got {
			t.Fatal("room got no clip note")
		}
		if strings.Contains(string(u), `"kind":"voice"`) {
			return
		}
	}
	t.Fatal("no voice clip note")
}
