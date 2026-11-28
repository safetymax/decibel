package app

import (
	"crypto/ed25519"
	"fmt"
	"strings"
	"testing"
	"time"

	"decibel/internal/hub/hubtest"
	"decibel/internal/profile"
	"decibel/internal/proto"
)

func signedProfile(c *hubtest.Client, fp string, updated int64, extra string) map[string]any {
	doc := fmt.Sprintf(`{"accent":"#ff8800",%s"name":"Max","server_fp":"%s","updated_at":%d,"v":1}`, extra, fp, updated)
	sig := ed25519.Sign(c.Key, append([]byte(profile.SigContext), doc...))
	return map[string]any{"doc": doc, "sig": proto.B64(sig)}
}

func TestProfileSetBroadcasts(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	mustT(t)(e.owner.Request("profile.set", signedProfile(e.owner, e.app.FP, 100, "")))
	d, ok := b.Next("profile.update", 2*time.Second)
	if !ok || !strings.Contains(string(d), `\"name\":\"Max\"`) || !strings.Contains(string(d), `"sig"`) {
		t.Fatalf("no/odd profile.update: %s", d)
	}
	c := e.join(3)
	if !strings.Contains(string(c.Welcome), `\"name\":\"Max\"`) {
		t.Fatal("profile not in welcome members")
	}
}

func TestOlderUpdatedAtRejected(t *testing.T) {
	e := newEnv(t)
	mustT(t)(e.owner.Request("profile.set", signedProfile(e.owner, e.app.FP, 100, "")))
	_, er := e.owner.Request("profile.set", signedProfile(e.owner, e.app.FP, 100, ""))
	wantErr(t, er, "stale")
}

func TestProfileForOtherServerRejected(t *testing.T) {
	e := newEnv(t)
	_, er := e.owner.Request("profile.set", signedProfile(e.owner, strings.Repeat("0", 32), 100, ""))
	wantErr(t, er, "wrong_server")
}

func TestAssetByOtherUploaderRejected(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	f, err := e.app.Files.Put(e.owner.Pub(), strings.NewReader("\x89PNG\r\n\x1a\nowner's"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	_, er := b.Request("profile.set", signedProfile(b, e.app.FP, 5, `"avatar":"`+f.Hash+`",`))
	wantErr(t, er, "bad_asset")
	mustT(t)(e.owner.Request("profile.set", signedProfile(e.owner, e.app.FP, 5, `"avatar":"`+f.Hash+`",`)))
}

func TestAvatarSizeLimit(t *testing.T) {
	e := newEnv(t)
	e.app.C().Profiles.AvatarMaxKB = 1
	f, _ := e.app.Files.Put(e.owner.Pub(), strings.NewReader("\x89PNG\r\n\x1a\n"+strings.Repeat("x", 2000)), 1<<20)
	_, er := e.owner.Request("profile.set", signedProfile(e.owner, e.app.FP, 5, `"avatar":"`+f.Hash+`",`))
	wantErr(t, er, "bad_asset")
}
