package app

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func calmWav(ms int, amp float64) []byte {
	rate := 24000
	n := rate * ms / 1000
	b := make([]byte, 44+2*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(int16(amp*32767*math.Sin(2*math.Pi*440*float64(i)/float64(rate)))))
	}
	return b
}

func TestSoundboard(t *testing.T) {
	e, ch := voiceEnv(t)
	b := e.join(2)
	f, err := e.app.Files.Put(e.owner.Pub(), bytes.NewReader(calmWav(800, 0.14)), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	loud, _ := e.app.Files.Put(e.owner.Pub(), bytes.NewReader(calmWav(800, 0.95)), 1<<20)
	// Managing sounds needs MANAGE_SERVER; loud clips are refused even if uploaded some other way.
	_, er := b.Request("sound.create", map[string]any{"name": "airhorn", "hash": f.Hash})
	wantErr(t, er, "forbidden")
	_, er = e.owner.Request("sound.create", map[string]any{"name": "loud", "hash": loud.Hash})
	wantErr(t, er, "bad_sound")
	var cr struct{ ID int64 }
	json.Unmarshal(mustT(t)(e.owner.Request("sound.create", map[string]any{"name": "Drum roll", "hash": f.Hash})), &cr)
	if up, ok := b.Next("sounds.update", 2*time.Second); !ok || !strings.Contains(string(up), "Drum roll") {
		t.Fatalf("no sounds.update: %s", up)
	}
	// Off by default: the host opts in.
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	_, er = b.Request("sound.play", map[string]any{"id": cr.ID})
	wantErr(t, er, "soundboard_off")
	c := *e.app.C()
	c.Voice.Soundboard = true
	e.app.cfg.Store(&c)
	// Only people in the voice channel get the note; the owner isn't in voice.
	mustT(t)(b.Request("sound.play", map[string]any{"id": cr.ID}))
	if n, ok := b.Next("sound.played", 2*time.Second); !ok || !strings.Contains(string(n), f.Hash) {
		t.Fatalf("player didn't get sound.played: %s", n)
	}
	if _, ok := e.owner.Next("sound.played", 300*time.Millisecond); ok {
		t.Fatal("someone outside voice got the sound")
	}
	// No bursts: one sound every 3 s per person.
	_, er = b.Request("sound.play", map[string]any{"id": cr.ID})
	wantErr(t, er, "rate_limited")
	// Muted people can't play sounds.
	e.app.lastSent = map[string]time.Time{}
	mustT(t)(b.Request("voice.self", map[string]any{"muted": true}))
	_, er = b.Request("sound.play", map[string]any{"id": cr.ID})
	wantErr(t, er, "muted")
	// Delete.
	mustT(t)(e.owner.Request("sound.delete", map[string]any{"id": cr.ID}))
	if list, _ := e.app.Store.Sounds(); len(list) != 0 {
		t.Fatal("sound not deleted")
	}
	// Welcome carries the flag and the list.
	if w := string(e.join(3).Welcome); !strings.Contains(w, `"soundboard":true`) || !strings.Contains(w, `"sounds":[]`) {
		t.Fatalf("welcome lacks soundboard: %.300s", w)
	}
}
