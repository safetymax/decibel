package botkit_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"decibel/internal/app"
	"decibel/botkit"
	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/profile"
	"decibel/internal/proto"
	"decibel/internal/store"
	"decibel/internal/web"

	"net/http/httptest"
)

func TestBotJoinsPostsAndIsPinned(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Server.DataDir = dir
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	defer st.Close()
	a, err := app.New(cfg, "", st, ed25519.NewKeyFromSeed(hubtest.Seed(200)))
	if err != nil {
		t.Fatal(err)
	}
	web.Mount(a, fstest.MapFS{"index.html": {Data: []byte("x")}}, web.Options{})
	srv := httptest.NewTLSServer(a.Handler())
	defer srv.Close()
	code, err := a.Guard.CreateInvite(ed25519.NewKeyFromSeed(hubtest.Seed(200)).Public().(ed25519.PublicKey), 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := botkit.ParseInvite(strings.Replace(a.InviteLink(code), "decibel://", "decibel://", 1))
	if err != nil {
		t.Fatal(err)
	}
	host := strings.TrimPrefix(srv.URL, "https://")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Wrong fingerprint: refused before logging in.
	bad := &botkit.Client{Host: host, FP: strings.Repeat("A", 32), Key: ed25519.NewKeyFromSeed(hubtest.Seed(7)), InsecureTLS: true}
	var pe *proto.Error
	if err := bad.Run(ctx, &proto.Join{Invite: inv.Code, AcceptRules: true}); !errors.As(err, &pe) || pe.Code != "fp_mismatch" {
		t.Fatalf("pinning: %v", err)
	}

	got := make(chan string, 4)
	c := &botkit.Client{Host: host, FP: inv.FP, Key: ed25519.NewKeyFromSeed(hubtest.Seed(8)), InsecureTLS: true}
	c.OnWelcome = func(json.RawMessage) {
		if err := c.SetProfile(ctx, profile.Profile{Name: "Test Bot", Accent: "#9db7d5", Bot: true}); err != nil {
			got <- "profile: " + err.Error()
			return
		}
		r, err := c.Request(ctx, "msg.send", map[string]any{"channel_id": firstText(a), "body": "hello from a bot"})
		if err != nil {
			got <- "send: " + err.Error()
			return
		}
		got <- string(r)
	}
	go c.Run(ctx, &proto.Join{Invite: inv.Code, AcceptRules: true})
	select {
	case r := <-got:
		if !strings.Contains(r, "hello from a bot") {
			t.Fatal(r)
		}
	case <-ctx.Done():
		t.Fatal("bot never got in")
	}
	m, _ := st.Member(c.Key.Public().(ed25519.PublicKey))
	if m == nil || !strings.Contains(m.Profile, `"bot":true`) {
		t.Fatalf("bot profile not stored: %+v", m)
	}
}

func firstText(a *app.App) int64 {
	chs, _ := a.Store.Channels()
	for _, c := range chs {
		if c.Kind == "text" {
			return c.ID
		}
	}
	return 0
}

func TestParseInvite(t *testing.T) {
	i, err := botkit.ParseInvite("decibel://example.org/?fp=314b3316aaaaaaaaaaaaaaaaaaaaaaaa&i=abc")
	if err != nil || i.Host != "example.org:7700" || i.FP != "314B3316AAAAAAAAAAAAAAAAAAAAAAAA" || i.Code != "abc" {
		t.Fatalf("%+v %v", i, err)
	}
	if _, err := botkit.ParseInvite("https://x"); err == nil {
		t.Error("accepted a non-invite")
	}
}
