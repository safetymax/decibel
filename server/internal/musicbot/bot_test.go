package musicbot

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decibel/internal/app"
	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/proto"
	"decibel/internal/store"
	"decibel/internal/voice"
)

// fakeYTDLP answers lookups with one song and "downloads" the test tone.
func fakeYTDLP(t *testing.T) string {
	tone, _ := filepath.Abs("testdata/tone.webm")
	p := filepath.Join(t.TempDir(), "yt-dlp")
	script := `#!/bin/sh
case "$*" in
  *--version*) echo 2026.11.01 ;;
  *--print*) printf 'NA\tNA\tNA\tA movie shelf\njNQXAC9IVRw\t2\tjawed\tMe at the zoo\n' ;;
  *"-o -"*) cat '` + tone + `' ;;
esac
`
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMusicBotPlays(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Join.RequireRules = false
	cfg.Server.DataDir = dir
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	defer st.Close()
	a, err := app.New(cfg, "", st, ed25519.NewKeyFromSeed(hubtest.Seed(200)))
	if err != nil {
		t.Fatal(err)
	}
	udp, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err := a.EnableVoice(voice.Options{UDPConn: udp, Loopback: true}); err != nil {
		t.Fatal(err)
	}
	defer func() { a.Voice.Close(); udp.Close() }()
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	owner, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{SetupCode: a.Guard.EnsureSetupCode()})
	if e != nil {
		t.Fatal(e)
	}
	var w struct {
		Channels []struct {
			ID   int64
			Kind string
		}
	}
	json.Unmarshal(owner.Welcome, &w)
	var text, room int64
	for _, c := range w.Channels {
		if c.Kind == "text" && text == 0 {
			text = c.ID
		}
		if c.Kind == "voice" && room == 0 {
			room = c.ID
		}
	}

	m := New(a)
	m.YT.Fixed = fakeYTDLP(t)
	if _, err := a.PatchConfig(nil, true, map[string]any{"musicbot": map[string]any{"enabled": true, "name": "Tunes"}}, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	go m.Run(ctx)
	var bot *Bot
	for bot == nil || bot.Status() != "online, waiting for !play" {
		if ctx.Err() != nil {
			t.Fatalf("bot never came online: %+v", m.Status())
		}
		time.Sleep(50 * time.Millisecond)
		bot = m.Bot()
	}
	botTok := bot.c.Token()

	// not in voice yet
	mustSend := func(body string) {
		if _, er := owner.Request("msg.send", map[string]any{"channel_id": text, "body": body}); er != nil {
			t.Fatal(er)
		}
	}
	mustSend("!play me at the zoo")
	if !waitMsg(t, owner, "Join a voice channel first") {
		t.Fatal("no 'join voice first' reply")
	}
	if _, er := owner.Request("voice.join", map[string]any{"channel_id": room}); er != nil {
		t.Fatal(er)
	}
	time.Sleep(200 * time.Millisecond)
	mustSend("!play me at the zoo")
	// the card shows up in the voice channel's chat, with buttons
	var cardID int64
	deadline := time.Now().Add(10 * time.Second)
	for cardID == 0 && time.Now().Before(deadline) {
		d, ok := owner.Next("msg.new", time.Until(deadline))
		if !ok {
			break
		}
		var mm struct {
			Message struct {
				ID        int64
				ChannelID int64 `json:"channel_id"`
				Body      string
				Buttons   []struct{ ID string }
			}
		}
		json.Unmarshal(d, &mm)
		if mm.Message.ChannelID == room && strings.Contains(mm.Message.Body, "Me at the zoo") && len(mm.Message.Buttons) == 3 {
			cardID = mm.Message.ID
		}
	}
	if cardID == 0 {
		t.Fatal("no now-playing card")
	}
	// audio reaches the server, and the card is pinned in the room
	var in uint64
	var card int64
	for i := 0; i < 40 && (in == 0 || card == 0); i++ {
		for _, s := range a.Voice.Stats() {
			if s.Token == botTok {
				in = s.PacketsIn
			}
		}
		for _, p := range a.Voice.Participants(room) {
			if p.Token == botTok {
				card = p.Card
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if in == 0 || card != cardID {
		t.Fatalf("packets %d, card %d (want %d)", in, card, cardID)
	}
	// it shows as speaking while it plays (the waveform ring; the bot sends no audio levels)
	speaking := false
	for i := 0; i < 40 && !speaking; i++ {
		for _, p := range a.Voice.Participants(room) {
			if p.Token == botTok && p.Speaking {
				speaking = true
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !speaking {
		t.Fatal("the playing bot never shows as speaking")
	}
	// the pause button works for people in the room
	if _, er := owner.Request("msg.press", map[string]any{"message_id": cardID, "button": "pause"}); er != nil {
		t.Fatal(er)
	}
	for i := 0; i < 30; i++ {
		bot.mu.Lock()
		p := bot.q.Paused
		bot.mu.Unlock()
		if p {
			break
		}
		if i == 29 {
			t.Fatal("pause button did nothing")
		}
		time.Sleep(50 * time.Millisecond)
	}
	mustSend("!leave")
	for i := 0; i < 40 && a.Voice.Channel(botTok) != 0; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if a.Voice.Channel(botTok) != 0 {
		t.Fatal("bot did not leave")
	}
	// turning it off stops the bot
	a.PatchConfig(nil, true, map[string]any{"musicbot": map[string]any{"enabled": false}}, nil)
	for i := 0; i < 100 && m.Bot() != nil; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if m.Bot() != nil {
		t.Fatal("bot still running after turning it off")
	}
	_ = ident.AccountToken
}

func waitMsg(t *testing.T, c *hubtest.Client, text string) bool {
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		d, ok := c.Next("msg.new", time.Until(deadline))
		if !ok {
			return false
		}
		if strings.Contains(string(d), text) {
			return true
		}
	}
	return false
}
