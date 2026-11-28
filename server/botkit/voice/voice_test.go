package voice_test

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
	"testing/fstest"
	"time"

	"decibel/internal/app"
	"decibel/botkit"
	bv "decibel/botkit/voice"
	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/proto"
	"decibel/internal/store"
	"decibel/internal/voice"
	"decibel/internal/web"
)

func TestBotPlaysIntoVoice(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Server.DataDir = dir
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	defer st.Close()
	owner := ed25519.NewKeyFromSeed(hubtest.Seed(200))
	a, err := app.New(cfg, "", st, owner)
	if err != nil {
		t.Fatal(err)
	}
	udp, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err := a.EnableVoice(voice.Options{UDPConn: udp, Loopback: true}); err != nil {
		t.Fatal(err)
	}
	defer func() { a.Voice.Close(); udp.Close() }()
	web.Mount(a, fstest.MapFS{"index.html": {Data: []byte("x")}}, web.Options{})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	code, _ := a.Guard.CreateInvite(owner.Public().(ed25519.PublicKey), 1, 0, nil)
	inv, _ := botkit.ParseInvite(a.InviteLink(code))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := &botkit.Client{Host: strings.TrimPrefix(srv.URL, "http://"), FP: inv.FP, Key: ed25519.NewKeyFromSeed(hubtest.Seed(9)), Plain: true}
	ready := make(chan json.RawMessage, 1)
	c.OnWelcome = func(w json.RawMessage) { ready <- w }
	go c.Run(ctx, &proto.Join{Invite: inv.Code, AcceptRules: true})
	var w struct {
		Channels []struct {
			ID   int64
			Kind string
		}
	}
	select {
	case b := <-ready:
		json.Unmarshal(b, &w)
	case <-ctx.Done():
		t.Fatal("bot did not connect")
	}
	var ch int64
	for _, x := range w.Channels {
		if x.Kind == "voice" {
			ch = x.ID
		}
	}
	if ch == 0 {
		t.Fatal("no voice channel")
	}
	vc, err := bv.Join(ctx, c, ch)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open("testdata/tone.webm")
	defer f.Close()
	t0 := time.Now()
	if err := vc.Play(ctx, bv.NewWebM(f), nil); err != nil {
		t.Fatal(err)
	}
	if el := time.Since(t0); el < 1700*time.Millisecond {
		t.Fatalf("not paced: 2 s of audio took %v", el)
	}
	tok := ident.AccountToken(c.Key.Public().(ed25519.PublicKey))
	var in uint64
	for i := 0; i < 20 && in == 0; i++ {
		for _, s := range a.Voice.Stats() {
			if s.Token == tok {
				in = s.PacketsIn
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if in < 50 || vc.Sent.Load() < 90 {
		t.Fatalf("server got %d packets, bot sent %d", in, vc.Sent.Load())
	}
	vc.Leave()
	time.Sleep(100 * time.Millisecond)
	if a.Voice.Channel(tok) != 0 {
		t.Fatal("bot still in voice")
	}
}
