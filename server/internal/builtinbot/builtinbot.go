// Package builtinbot has what Decibel's built-in bots (music, helper) share: an in-memory connection to
// their own server (pipe.go), a key file per bot, and the first join with an invite the server makes itself.
// The bots then use only the public bot API (decibel/botkit), like any bot.
package builtinbot

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"decibel/botkit"
	"decibel/internal/app"
	"decibel/internal/proto"
)

// Key loads (or makes) a bot's key in <data>/<name>.key.
func Key(a *app.App, name string) (ed25519.PrivateKey, error) {
	p := filepath.Join(a.C().Server.DataDir, name+".key")
	if b, err := os.ReadFile(p); err == nil {
		seed, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err == nil && len(seed) == ed25519.SeedSize {
			return ed25519.NewKeyFromSeed(seed), nil
		}
	}
	seed := make([]byte, ed25519.SeedSize)
	rand.Read(seed)
	if err := os.WriteFile(p, []byte(hex.EncodeToString(seed)+"\n"), 0o600); err != nil {
		return nil, err
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// Connect returns a botkit client wired to the server through memory (served until ctx ends) and the join
// it needs the first time (nil once the key is a member).
func Connect(ctx context.Context, a *app.App, key ed25519.PrivateKey) (*botkit.Client, *proto.Join, error) {
	l := NewPipe()
	go Serve(ctx, l, a.Handler())
	c := &botkit.Client{Host: "decibel.internal", FP: a.FP, Key: key, Plain: true, Dial: l.Dial}
	a.MarkBuiltinBot(key.Public().(ed25519.PublicKey))
	if a.Store.IsMember(key.Public().(ed25519.PublicKey)) {
		return c, nil, nil
	}
	code, err := a.Guard.CreateInvite(a.Key.Public().(ed25519.PublicKey), 1, time.Now().Add(10*time.Minute).UnixMilli(), nil)
	if err != nil {
		return nil, nil, err
	}
	return c, &proto.Join{Invite: code, AcceptRules: true}, nil
}
