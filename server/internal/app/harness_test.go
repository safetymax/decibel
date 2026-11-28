package app

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"decibel/internal/config"
	"decibel/internal/hub/hubtest"
	"decibel/internal/proto"
	"decibel/internal/store"
)

type env struct {
	t     *testing.T
	app   *App
	srv   *httptest.Server
	owner *hubtest.Client
}

func newEnv(t *testing.T) *env {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Join.RequireRules = false
	cfg.Server.DataDir = dir
	st, err := store.Open(filepath.Join(dir, "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	a, err := New(cfg, filepath.Join(dir, "decibel.toml"), st, ed25519.NewKeyFromSeed(hubtest.Seed(200)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	owner, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{SetupCode: a.Guard.EnsureSetupCode()})
	if e != nil {
		t.Fatal(e)
	}
	return &env{t: t, app: a, srv: srv, owner: owner}
}

// join makes a new member via an owner-created invite.
func (e *env) join(seed byte) *hubtest.Client {
	e.t.Helper()
	r, er := e.owner.Request("invite.create", map[string]any{"max_uses": 1})
	if er != nil {
		e.t.Fatal(er)
	}
	var inv struct{ Code, Link string }
	json.Unmarshal(r, &inv)
	c, er := hubtest.Dial(e.t, e.srv.URL, hubtest.Seed(seed), &proto.Join{Invite: inv.Code})
	if er != nil {
		e.t.Fatal(er)
	}
	return c
}

func (e *env) firstChannel() int64 {
	var w struct{ Channels []struct{ ID int64; Kind string } }
	json.Unmarshal(e.owner.Welcome, &w)
	for _, c := range w.Channels {
		if c.Kind == "text" {
			return c.ID
		}
	}
	e.t.Fatal("no text channel")
	return 0
}

func mustT(t *testing.T) func(json.RawMessage, *proto.Error) json.RawMessage {
	return func(r json.RawMessage, e *proto.Error) json.RawMessage {
		t.Helper()
		if e != nil {
			t.Fatalf("request failed: %v", e)
		}
		return r
	}
}

func wantErr(t *testing.T, e *proto.Error, code string) {
	t.Helper()
	if e == nil || e.Code != code {
		t.Fatalf("want error %s, got %v", code, e)
	}
}
