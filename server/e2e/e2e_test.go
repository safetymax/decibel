package e2e

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"decibel/internal/app"
	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/profile"
	"decibel/internal/proto"
	"decibel/internal/store"
	"decibel/internal/web"
)

func TestTwoClientsJoinChatAndSeeProfile(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Server.DataDir = dir
	cfg.Join.PowBits = 8
	st, err := store.Open(filepath.Join(dir, "decibel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, err := app.New(cfg, filepath.Join(dir, "decibel.toml"), st, ed25519.NewKeyFromSeed(hubtest.Seed(42)))
	if err != nil {
		t.Fatal(err)
	}
	web.Mount(a, fstest.MapFS{"index.html": {Data: []byte("x")}}, web.Options{})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	// A claims ownership with the setup code.
	A, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{SetupCode: a.Guard.EnsureSetupCode()})
	if e != nil {
		t.Fatal(e)
	}
	raw, e := A.Request("invite.create", map[string]any{"max_uses": 1})
	if e != nil {
		t.Fatal(e)
	}
	var inv struct{ Code string }
	json.Unmarshal(raw, &inv)

	// B joins with the invite, accepting rules and solving the proof of work.
	B, e := hubtest.Dial(t, srv.URL, hubtest.Seed(2), &proto.Join{Invite: inv.Code, AcceptRules: true})
	if e != nil {
		t.Fatal(e)
	}
	var w struct{ Channels []struct{ ID int64; Kind string } }
	json.Unmarshal(B.Welcome, &w)
	var ch int64
	for _, c := range w.Channels {
		if c.Kind == "text" {
			ch = c.ID
		}
	}
	if _, e := B.Request("msg.send", map[string]any{"channel_id": ch, "body": "hi from B"}); e != nil {
		t.Fatal(e)
	}
	if d, ok := A.Next("msg.new", 2*time.Second); !ok || !strings.Contains(string(d), "hi from B") {
		t.Fatalf("A did not receive msg.new: %s", d)
	}

	// B publishes a profile with an effect; A receives it and the signature verifies.
	doc := fmt.Sprintf(`{"accent":"#ff8800","effect":{"duration_ms":4000,"layers":[{"color":"#ffd27f","kind":"frame","style":"glow","target":"avatar","width":3}],"loop":true,"trigger":"always","v":1},"name":"Bee","server_fp":"%s","updated_at":%d,"v":1}`, a.FP, time.Now().UnixMilli())
	sig := ed25519.Sign(B.Key, append([]byte(profile.SigContext), doc...))
	if _, e := B.Request("profile.set", map[string]any{"doc": doc, "sig": proto.B64(sig)}); e != nil {
		t.Fatal(e)
	}
	d, ok := A.Next("profile.update", 2*time.Second)
	if !ok {
		t.Fatal("A did not receive profile.update")
	}
	var pu struct {
		Profile string
		Sig     proto.B64
	}
	json.Unmarshal(d, &pu)
	if _, err := profile.Verify([]byte(pu.Profile), pu.Sig, B.Pub(), a.FP); err != nil {
		t.Fatalf("forwarded profile does not verify: %v", err)
	}
}
