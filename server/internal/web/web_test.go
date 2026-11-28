package web

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"testing/fstest"

	"decibel/internal/app"
	"decibel/internal/config"
	"decibel/internal/directory"
	"decibel/internal/hub/hubtest"
	"decibel/internal/ident"
	"decibel/internal/proto"
	"decibel/internal/store"
)

type env struct {
	app   *app.App
	srv   *httptest.Server
	owner *hubtest.Client
	token string
}

func newEnv(t *testing.T) *env { return newEnvSeed(t, 200) }

func newEnvSeed(t *testing.T, seed byte) *env {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Join.PowBits = 4
	cfg.Server.DataDir = dir
	cfg.Server.Name = "Label Test"
	cfg.Join.Rules = "be nice"
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	t.Cleanup(func() { st.Close() })
	a, err := app.New(cfg, "", st, ed25519.NewKeyFromSeed(hubtest.Seed(seed)))
	if err != nil {
		t.Fatal(err)
	}
	Mount(a, fstest.MapFS{"index.html": {Data: []byte("<html>client</html>")}}, Options{})
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	owner, e := hubtest.Dial(t, srv.URL, hubtest.Seed(1), &proto.Join{SetupCode: a.Guard.EnsureSetupCode()})
	if e != nil {
		t.Fatal(e)
	}
	var w struct {
		SessionToken string `json:"session_token"`
	}
	json.Unmarshal(owner.Welcome, &w)
	return &env{app: a, srv: srv, owner: owner, token: w.SessionToken}
}

func upload(t *testing.T, url, token, kind string, data []byte) (*http.Response, map[string]any) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "x.bin")
	fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", url+"/api/upload?kind="+kind, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	res.Body.Close()
	return res, out
}

func TestUploadRequiresValidSessionToken(t *testing.T) {
	e := newEnv(t)
	if res, _ := upload(t, e.srv.URL, "", "file", []byte("hi")); res.StatusCode != 401 {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	if res, _ := upload(t, e.srv.URL, "bogus", "file", []byte("hi")); res.StatusCode != 401 {
		t.Fatalf("bad token: %d", res.StatusCode)
	}
	res, out := upload(t, e.srv.URL, e.token, "file", []byte("hello world"))
	if res.StatusCode != 200 || out["hash"] != "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9" {
		t.Fatalf("upload: %d %v", res.StatusCode, out)
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("no CORS on upload")
	}
}

func TestUploadKindLimits(t *testing.T) {
	e := newEnv(t)
	e.app.C().Profiles.EmojiMaxKB = 1
	res, out := upload(t, e.srv.URL, e.token, "emoji", bytes.Repeat([]byte("x"), 2000))
	if res.StatusCode != 413 || out["code"] != "too_large" {
		t.Fatalf("emoji limit: %d %v", res.StatusCode, out)
	}
}

func TestQuotaExceededIs507(t *testing.T) {
	e := newEnv(t)
	e.app.C().Limits.StorageQuotaGB = 10.0 / (1 << 30) // 10 bytes
	res, out := upload(t, e.srv.URL, e.token, "file", []byte("this is more than ten bytes"))
	if res.StatusCode != 507 || out["code"] != "storage_full" {
		t.Fatalf("got %d %v", res.StatusCode, out)
	}
}

func TestSVGServedAsAttachment(t *testing.T) {
	e := newEnv(t)
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	_, out := upload(t, e.srv.URL, e.token, "file", svg)
	res, err := http.Get(e.srv.URL + "/f/" + out["hash"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("content-type %s", ct)
	}
	if !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Error("not attachment")
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Error("missing hardening headers")
	}
	png := []byte("\x89PNG\r\n\x1a\n0000")
	_, out = upload(t, e.srv.URL, e.token, "file", png)
	res, _ = http.Get(e.srv.URL + "/f/" + out["hash"].(string))
	if res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Content-Disposition") != "" {
		t.Errorf("png served wrong: %v", res.Header)
	}
	if res, _ := http.Get(e.srv.URL + "/f/..%2F..%2Fetc%2Fpasswd"); res.StatusCode != 404 {
		t.Errorf("traversal status %d", res.StatusCode)
	}
}

func TestLabelReflectsConfig(t *testing.T) {
	e := newEnv(t)
	e.app.C().Join.PasswordHash = config.HashJoinPassword("x")
	e.app.C().Retention.MessageDays = 30
	res, err := http.Get(e.srv.URL + "/api/label")
	if err != nil {
		t.Fatal(err)
	}
	var l map[string]any
	json.NewDecoder(res.Body).Decode(&l)
	join := l["join"].(map[string]any)
	if l["name"] != "Label Test" || l["fingerprint"] != e.app.FP || l["host_can_read"] != true || l["rules"] != "be nice" ||
		join["password"] != true || join["invite_only"] != true || l["retention_days"] != float64(30) || l["e2ee_dms"] != true || l["dm_mailboxes"] != true {
		t.Fatalf("label %v", l)
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("label needs CORS")
	}
	if l["tls"] != "none" { // newEnv mounts with empty Options
		t.Fatalf("label tls = %v, want none", l["tls"])
	}
}

func TestLabelReportsTLSKind(t *testing.T) {
	for in, want := range map[string]string{"self": "self", "files": "ca", "tailscale": "ca", "none": "none"} {
		if got := Label(newEnv(t).app, Options{TLS: in})["tls"]; got != want {
			t.Errorf("TLS %q: label tls = %v, want %q", in, got, want)
		}
	}
}

func TestClientServedWithCSP(t *testing.T) {
	e := newEnv(t)
	e.app.C().Server.ServeWebClient = true
	for _, p := range []string{"/", "/some/spa/route"} {
		res, _ := http.Get(e.srv.URL + p)
		b, _ := io.ReadAll(res.Body)
		if !strings.Contains(string(b), "client") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Fatalf("%s: %s %v", p, b, res.Header)
		}
	}
}

func TestDebugRequiresOwnerToken(t *testing.T) {
	e := newEnv(t)
	if res, _ := http.Get(e.srv.URL + "/debug"); res.StatusCode != 403 {
		t.Fatalf("debug open: %d", res.StatusCode)
	}
	res, _ := http.Get(e.srv.URL + "/debug?token=" + e.token)
	if res.StatusCode != 200 {
		t.Fatalf("owner debug: %d", res.StatusCode)
	}
}

func TestSetupPageOnlyWithoutOwner(t *testing.T) {
	e := newEnv(t)
	res, _ := http.Get(e.srv.URL + "/setup")
	b, _ := io.ReadAll(res.Body)
	if strings.Contains(string(b), "setup code") && res.StatusCode == 200 {
		t.Fatal("setup page still shows a code after owner exists")
	}
}

func TestLabelSaysWhetherClaimable(t *testing.T) {
	e := newEnv(t) // the env already claimed ownership
	res, _ := http.Get(e.srv.URL + "/api/label")
	var l map[string]any
	json.NewDecoder(res.Body).Decode(&l)
	if l["claimable"] != false {
		t.Fatalf("claimable %v", l["claimable"])
	}
}

func TestClientOnlyHandlerServesSPAWithCSP(t *testing.T) {
	h := ClientHandler(fstest.MapFS{"index.html": {Data: []byte("<html>client</html>")}, "assets/a.js": {Data: []byte("js")}})
	srv := httptest.NewServer(h)
	defer srv.Close()
	for _, p := range []string{"/", "/some/route", "/assets/a.js"} {
		res, _ := http.Get(srv.URL + p)
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Security-Policy"), "connect-src 'self' wss: https: ws://127.0.0.1:*") || len(b) == 0 {
			t.Fatalf("%s: %d %v", p, res.StatusCode, res.Header)
		}
	}
	if res, _ := http.Get(srv.URL + "/api/upload"); res.Header.Get("Content-Type") == "application/json" {
		t.Fatal("client-only mode must not expose server APIs")
	}
}

func TestServerDoesNotServeClientByDefault(t *testing.T) {
	e := newEnv(t) // default config: serve_web_client = false
	res, _ := http.Get(e.srv.URL + "/")
	b, _ := io.ReadAll(res.Body)
	if strings.Contains(string(b), "<html>client</html>") || !strings.Contains(string(b), "Decibel app") {
		t.Fatalf("root served: %s", b)
	}
}

func TestSetupPagePointsToLocalClient(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Server.DataDir = dir
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	defer st.Close()
	a, _ := app.New(cfg, "", st, ed25519.NewKeyFromSeed(hubtest.Seed(200)))
	Mount(a, fstest.MapFS{"index.html": {Data: []byte("x")}}, Options{Dev: true})
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	res, _ := http.Get(srv.URL + "/setup")
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), "http://127.0.0.1:5420/?invite=") {
		t.Fatalf("setup page: %s", b)
	}
}

func TestSetupPageShowsReachability(t *testing.T) {
	e := newEnv(t)
	res, err := http.Get(e.srv.URL + "/setup")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	page := string(b)
	if !strings.Contains(page, "Reachable from the internet:") || !strings.Contains(page, `class="bad">No<`) || !strings.Contains(page, "port_mapping") {
		t.Fatalf("setup page lacks the reachability verdict and fix:\n%s", page)
	}
}

func TestSetupPageHidesReachabilityFromOutsiders(t *testing.T) {
	e := newEnv(t)
	// Claim happened in newEnv (owner joined with the setup code), so /setup is public now.
	req := httptest.NewRequest("GET", "/setup", nil)
	req.RemoteAddr = "203.0.113.9:40000" // somebody on the internet
	w := httptest.NewRecorder()
	e.app.Handler().ServeHTTP(w, req)
	if strings.Contains(w.Body.String(), "Reachable from the internet") {
		t.Fatal("outsiders must not see router details or trigger a test connection")
	}
}

func TestEmptyUploadRejected(t *testing.T) {
	e := newEnv(t)
	res, out := upload(t, e.srv.URL, e.token, "avatar", nil)
	if res.StatusCode != 400 || out["code"] != "empty_file" {
		t.Fatalf("got %d %v", res.StatusCode, out)
	}
}

func TestFlashingAvatarRefused(t *testing.T) {
	e := newEnv(t)
	pal := color.Palette{color.Black, color.White}
	g := &gif.GIF{}
	for i := 0; i < 6; i++ {
		img := image.NewPaletted(image.Rect(0, 0, 16, 16), pal)
		for k := range img.Pix {
			img.Pix[k] = uint8(i % 2)
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 8)
	}
	var b bytes.Buffer
	gif.EncodeAll(&b, g)
	res, out := upload(t, e.srv.URL, e.token, "avatar", b.Bytes())
	if res.StatusCode != 400 || out["code"] != "def_flash" {
		t.Fatalf("flashing gif: %d %v", res.StatusCode, out)
	}
	// The same file as a plain attachment is allowed (it doesn't play on profiles).
	res2, out2 := upload(t, e.srv.URL, e.token, "file", b.Bytes())
	if res2.StatusCode != 200 {
		t.Fatalf("attachment: %d", res2.StatusCode)
	}
	// ?still=1 serves the first frame as PNG.
	st, err := http.Get(e.srv.URL + "/f/" + out2["hash"].(string) + "?still=1")
	if err != nil || st.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("still: %v %s", err, st.Header.Get("Content-Type"))
	}
}

func TestServerIcon(t *testing.T) {
	e := newEnv(t)
	png := []byte("\x89PNG\r\n\x1a\n0000icon")
	res, out := upload(t, e.srv.URL, e.token, "icon", png)
	if res.StatusCode != 200 {
		t.Fatalf("upload: %d %v", res.StatusCode, out)
	}
	hash := out["hash"].(string)
	// Not a picture on this server: refused.
	if _, err := e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"server": map[string]any{"icon": strings.Repeat("a", 64)}}}); err == nil {
		t.Fatal("unknown icon accepted")
	}
	if _, err := e.owner.Request("server.config.set", map[string]any{"patch": map[string]any{"server": map[string]any{"icon": hash}}}); err != nil {
		t.Fatal(err)
	}
	r, _ := http.Get(e.srv.URL + "/api/label")
	var label map[string]any
	json.NewDecoder(r.Body).Decode(&label)
	if label["icon"] != hash {
		t.Fatalf("label icon %v", label["icon"])
	}
	// Nothing in the database references it, but GC keeps it.
	if n, err := e.app.Files.GC(-time.Hour); err != nil || n != 0 {
		t.Fatalf("gc removed %d (%v)", n, err)
	}
	if r, _ := http.Get(e.srv.URL + "/f/" + hash); r.StatusCode != 200 {
		t.Fatalf("icon gone: %d", r.StatusCode)
	}
}

func TestJoinLandingPage(t *testing.T) {
	e := newEnv(t)
	var inv struct{ Link string }
	json.Unmarshal(mustReq(t, e, "invite.create", map[string]any{"max_uses": 1}), &inv)
	code := inv.Link[strings.Index(inv.Link, "i=")+2:]
	res, _ := http.Get(e.srv.URL + "/join/" + code)
	b, _ := io.ReadAll(res.Body)
	page := string(b)
	if res.StatusCode != 200 || !strings.Contains(page, "Label Test") || !strings.Contains(page, "Download Decibel") || !strings.Contains(page, "decibel://") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("landing page: %d %s", res.StatusCode, page[:min(300, len(page))])
	}
	res, _ = http.Get(e.srv.URL + "/join/nonexistent1")
	b, _ = io.ReadAll(res.Body)
	if !strings.Contains(string(b), "expired or was used up") || strings.Contains(string(b), "decibel://") {
		t.Fatal("unknown invite shows a join link")
	}
	if res, _ := http.Get(e.srv.URL + "/join/<script>"); res.StatusCode != 404 {
		t.Fatalf("bad code: %d", res.StatusCode)
	}
}


func TestListingOptIn(t *testing.T) {
	e := newEnv(t)
	if res, _ := http.Get(e.srv.URL + "/api/listing"); res.StatusCode != 404 {
		t.Fatalf("unlisted server answered %d", res.StatusCode)
	}
	// only the owner may list; an admin patch is refused
	if _, err := e.app.PatchConfig(nil, false, map[string]any{"directory": map[string]any{"listed": true}}, nil); err == nil {
		t.Fatal("non-owner listed the server")
	}
	if _, err := e.app.PatchConfig(nil, true, map[string]any{"directory": map[string]any{"tags": []any{"bad tag!"}}}, nil); err == nil {
		t.Fatal("bad tag accepted")
	}
	if _, err := e.app.PatchConfig(nil, true, map[string]any{"directory": map[string]any{"listed": true, "about": "Games <and> chat", "tags": []any{"Games", "de"}, "lang": "de"}}, nil); err != nil {
		t.Fatal(err)
	}
	inv := e.app.C().Directory.Invite
	if inv == "" {
		t.Fatal("no public invite made")
	}
	res, err := http.Get(e.srv.URL + "/api/listing")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("listing: %v %v", err, res.StatusCode)
	}
	var l directory.Listing
	json.NewDecoder(res.Body).Decode(&l)
	if err := directory.Verify(l); err != nil {
		t.Fatalf("listing doesn't verify: %v (%+v)", err, l)
	}
	if l.Fingerprint != e.app.FP || l.Name != "Label Test" || l.About != "Games <and> chat" || len(l.Tags) != 2 || l.Tags[0] != "games" || !strings.Contains(l.Link, "i="+inv) {
		t.Fatalf("listing %+v", l)
	}
	// turning it on again keeps the same invite; deleting the invite makes a new one on the next save
	e.app.PatchConfig(nil, true, map[string]any{"directory": map[string]any{"about": "x"}}, nil)
	if e.app.C().Directory.Invite != inv {
		t.Fatal("invite changed")
	}
	e.app.Store.DeleteInvite(inv)
	if res, _ := http.Get(e.srv.URL + "/api/listing"); res.StatusCode != 404 {
		t.Fatal("listing with a deleted invite")
	}
	e.app.PatchConfig(nil, true, map[string]any{"directory": map[string]any{"about": "y"}}, nil)
	if c := e.app.C().Directory.Invite; c == "" || c == inv {
		t.Fatal("no new invite after the old one was deleted")
	}
}

func TestDirectoryBuild(t *testing.T) {
	e := newEnv(t)
	if _, err := e.app.PatchConfig(nil, true, map[string]any{"directory": map[string]any{"listed": true, "about": "hi"}}, nil); err != nil {
		t.Fatal(err)
	}
	good := e.srv.URL + " " + e.app.FP
	wrongFP := e.srv.URL + " AAAA-BBBB"
	d, problems := directory.Build(context.Background(), "Test dir", "", "me", []string{"# comment", good, good, wrongFP, "not a link", "http://127.0.0.1:1 X"})
	if len(d.Entries) != 1 || d.Entries[0].Name != "Label Test" {
		t.Fatalf("entries %+v", d.Entries)
	}
	if len(problems) != 3 || !strings.Contains(problems[0], "another server") {
		t.Fatalf("problems %q", problems)
	}
}

func TestSharedBanLists(t *testing.T) {
	a, b := newEnvSeed(t, 200), newEnvSeed(t, 201)
	bad := ed25519.NewKeyFromSeed(hubtest.Seed(50)).Public().(ed25519.PublicKey)
	badTok := ident.AccountToken(bad)
	// A bans two people; only one ban is shared
	if _, e := a.owner.Request("mod.ban", map[string]any{"token": badTok, "reason": "spam bots", "share": true}); e != nil {
		t.Fatal(e)
	}
	other := ident.AccountToken(ed25519.NewKeyFromSeed(hubtest.Seed(51)).Public().(ed25519.PublicKey))
	a.owner.Request("mod.ban", map[string]any{"token": other, "reason": "private matter"})
	l := a.app.BanList()
	if len(l.Entries) != 1 || l.Entries[0].Token != badTok || directory.VerifyBanList(l, a.app.FP) != nil {
		t.Fatalf("published list %+v", l)
	}
	// B follows A in block mode: the banned account can't join B
	b.app.PatchConfig(nil, true, map[string]any{"join": map[string]any{"invite_only": false, "require_rules": false}}, nil)
	if _, err := b.app.FollowBanList(a.srv.URL+" "+a.app.FP, "block"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.app.FollowBanList(a.srv.URL+" "+a.app.FP, "block"); err == nil {
		t.Fatal("followed twice")
	}
	b.app.RefreshBanFollows(context.Background())
	fs, _ := b.app.Store.BanFollows()
	if len(fs) != 1 || len(fs[0].Entries) != 1 || fs[0].Name != "Label Test" || fs[0].Error != "" {
		t.Fatalf("follow %+v", fs)
	}
	if _, e := hubtest.Dial(t, b.srv.URL, hubtest.Seed(50), &proto.Join{}); e == nil || e.Code != "shared_ban" {
		t.Fatalf("banned account joined B: %v", e)
	}
	// notify mode: they get in, moderators get a notice in the reports queue (once)
	b.app.Store.SetBanFollowMode(fs[0].ID, "notify")
	if _, e := hubtest.Dial(t, b.srv.URL, hubtest.Seed(50), &proto.Join{}); e != nil {
		t.Fatalf("notify mode refused: %v", e)
	}
	b.app.RefreshBanFollows(context.Background())
	b.app.RefreshBanFollows(context.Background())
	rs, _ := b.app.Store.Reports(true, 10)
	if len(rs) != 1 || rs[0].Reason != "shared_ban" || rs[0].Author != badTok || rs[0].MessageID >= 0 || !strings.Contains(rs[0].Body, "spam bots") {
		t.Fatalf("reports %+v", rs)
	}
	// A's key changes (another server at the same address): B stops using the list, with a reason
	c := newEnvSeed(t, 202)
	b.app.Store.DeleteBanFollow(fs[0].ID)
	b.app.FollowBanList(c.srv.URL+" "+a.app.FP, "block")
	b.app.RefreshBanFollows(context.Background())
	fs, _ = b.app.Store.BanFollows()
	if len(fs) != 1 || !strings.Contains(fs[0].Error, "another server's key") || len(fs[0].Entries) != 0 {
		t.Fatalf("key change not caught: %+v", fs)
	}
}

// linkEnv: a test server that other test servers can reach (plain http in dev mode).
func linkEnv(t *testing.T, seed byte, name string) (*env, int64) {
	e := newEnvSeed(t, seed)
	u, _ := url.Parse(e.srv.URL)
	e.app.Dev = true
	e.app.C().Server.PublicHost = u.Hostname()
	e.app.C().Server.Listen = u.Host
	e.app.C().Server.Name = name
	var w struct {
		Channels []struct {
			ID   int64
			Kind string
			Name string
		}
	}
	json.Unmarshal(e.owner.Welcome, &w)
	for _, c := range w.Channels {
		if c.Kind == "text" {
			return e, c.ID
		}
	}
	t.Fatal("no text channel")
	return nil, 0
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestLinkedChannels(t *testing.T) {
	a, chA := linkEnv(t, 210, "Friday Club")
	b, chB := linkEnv(t, 211, "Sister")
	r, e := a.owner.Request("link.offer", map[string]any{"channel_id": chA})
	if e != nil {
		t.Fatal(e)
	}
	var offer struct{ Code string }
	json.Unmarshal(r, &offer)
	// a wrong fingerprint in the code: B refuses to talk to A
	bad := strings.Replace(offer.Code, "fp="+a.app.FP, "fp="+b.app.FP, 1)
	if _, e := b.owner.Request("link.accept", map[string]any{"channel_id": chB, "code": bad}); e == nil {
		t.Fatal("accepted a code with another fingerprint")
	}
	if _, e := b.owner.Request("link.accept", map[string]any{"channel_id": chB, "code": offer.Code}); e != nil {
		t.Fatal(e)
	}
	// the code is used up
	if _, e := b.owner.Request("link.accept", map[string]any{"channel_id": chB, "code": offer.Code}); e == nil {
		t.Fatal("code worked twice")
	}
	la, lb := a.app.Store.LinkForChannel(chA), b.app.Store.LinkForChannel(chB)
	if la == nil || lb == nil || la.PeerName != "Sister" || lb.PeerName != "Friday Club" {
		t.Fatalf("links %+v %+v", la, lb)
	}
	find := func(e *env, ch int64, body string) *store.Message {
		ms, _ := e.app.Store.History(ch, 1<<62, 50)
		for _, m := range ms {
			if m.Body == body {
				return m
			}
		}
		return nil
	}
	send := func(e *env, ch int64, body string) int64 {
		r, er := e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": body})
		if er != nil {
			t.Fatal(er)
		}
		var out struct{ Message struct{ ID int64 } }
		json.Unmarshal(r, &out)
		return out.Message.ID
	}
	// A -> B
	id := send(a, chA, "hello @everyone from A")
	waitFor(t, "A's message on B", func() bool { return find(b, chB, "hello @​everyone from A") != nil })
	got := find(b, chB, "hello @​everyone from A")
	if got.Origin != "link:Friday Club" || got.Webhook == "" {
		t.Fatalf("linked message %+v", got)
	}
	// B -> A, and B's copy of A's message is not sent back (no loop)
	send(b, chB, "hi from B")
	waitFor(t, "B's message on A", func() bool { return find(a, chA, "hi from B") != nil })
	time.Sleep(200 * time.Millisecond)
	if find(a, chA, "hello @​everyone from A") != nil {
		t.Fatal("A's own message came back")
	}
	// a picture crosses the link (same content hash on B, attached to B's copy)
	f, err := a.app.Files.Put(ed25519.NewKeyFromSeed(hubtest.Seed(1)).Public().(ed25519.PublicKey), strings.NewReader("\x89PNG\r\n\x1a\nlinked picture"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, er := a.owner.Request("msg.send", map[string]any{"channel_id": chA, "body": "look at this", "attachments": []map[string]any{{"hash": f.Hash, "name": "pic.png"}}}); er != nil {
		t.Fatal(er)
	}
	waitFor(t, "picture on B", func() bool { m := find(b, chB, "look at this"); return m != nil && len(m.Attachments) == 1 })
	pm := find(b, chB, "look at this")
	if pm.Attachments[0].Hash != f.Hash || pm.Attachments[0].Name != "pic.png" || b.app.Files.Path(f.Hash) == "" || b.app.Store.File(f.Hash) == nil {
		t.Fatalf("attachment %+v", pm.Attachments)
	}
	// replies point at the right message on the other side, both ways
	hiB := find(a, chA, "hi from B") // B's message as A sees it
	if _, er := a.owner.Request("msg.send", map[string]any{"channel_id": chA, "body": "reply to B", "reply_to": hiB.ID}); er != nil {
		t.Fatal(er)
	}
	waitFor(t, "reply on B", func() bool { return find(b, chB, "reply to B") != nil })
	if r := find(b, chB, "reply to B"); r.ReplyTo == nil || *r.ReplyTo != find(b, chB, "hi from B").ID {
		t.Fatalf("reply on B points at %v", r.ReplyTo)
	}
	look := find(b, chB, "look at this") // A's message as B sees it
	b.owner.Request("msg.send", map[string]any{"channel_id": chB, "body": "nice pic", "reply_to": look.ID})
	waitFor(t, "reply on A", func() bool { return find(a, chA, "nice pic") != nil })
	if r := find(a, chA, "nice pic"); r.ReplyTo == nil || *r.ReplyTo != find(a, chA, "look at this").ID {
		t.Fatalf("reply on A points at %v", r.ReplyTo)
	}
	// edit + delete follow
	a.owner.Request("msg.edit", map[string]any{"id": id, "body": "edited on A"})
	waitFor(t, "edit on B", func() bool { return find(b, chB, "edited on A") != nil })
	a.owner.Request("msg.delete", map[string]any{"id": id})
	waitFor(t, "delete on B", func() bool { return find(b, chB, "edited on A") == nil })
	// the other server is down: the message waits in A's outbox, and arrives once B is reachable again
	la = a.app.Store.LinkForChannel(chA)
	a.app.Store.DB.Exec(`UPDATE links SET peer_base='http://127.0.0.1:1' WHERE id=?`, la.ID)
	send(a, chA, "sent while B was away")
	time.Sleep(300 * time.Millisecond)
	if id, _, _ := a.app.Store.NextLinkOut(la.ID); id == 0 {
		t.Fatal("message not kept in the outbox")
	}
	a.app.Store.DB.Exec(`UPDATE links SET peer_base=? WHERE id=?`, la.PeerBase, la.ID)
	for i := 0; i < 160 && find(b, chB, "sent while B was away") == nil; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if find(b, chB, "sent while B was away") == nil {
		t.Fatal("outbox message never arrived")
	}
	if id, _, _ := a.app.Store.NextLinkOut(la.ID); id != 0 {
		t.Fatal("outbox not emptied")
	}
	// a wrong secret is refused
	req, _ := http.NewRequest("POST", b.srv.URL+"/api/link/msg", strings.NewReader(`{"op":"new","ref":99,"name":"x","body":"spoof"}`))
	req.Header.Set("Authorization", "Bearer nope")
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Fatalf("wrong secret: %d", res.StatusCode)
	}
	// B mutes the link: A's messages are dropped on B, B's still reach A
	if _, e := b.owner.Request("link.mute", map[string]any{"channel_id": chB, "muted": true}); e != nil {
		t.Fatal(e)
	}
	send(a, chA, "while muted")
	send(b, chB, "B still talks")
	waitFor(t, "B's message on A while muted", func() bool { return find(a, chA, "B still talks") != nil })
	time.Sleep(200 * time.Millisecond)
	if find(b, chB, "while muted") != nil {
		t.Fatal("muted link still delivered")
	}
	b.owner.Request("link.mute", map[string]any{"channel_id": chB, "muted": false})
	// a flood from the other server is refused after LinkInPerMinute messages a minute
	lb = b.app.Store.LinkForChannel(chB)
	ok, refused := 0, 0
	for i := 0; i < app.LinkInPerMinute+5; i++ {
		req, _ := http.NewRequest("POST", a.srv.URL+"/api/link/msg", strings.NewReader(fmt.Sprintf(`{"op":"new","ref":%d,"name":"x","body":"flood %d"}`, 9000+i, i)))
		req.Header.Set("Authorization", "Bearer "+lb.OutSecret)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode == 429 {
			refused++
		} else if res.StatusCode == 200 {
			ok++
		}
	}
	if refused == 0 || ok > app.LinkInPerMinute {
		t.Fatalf("flood: %d taken, %d refused", ok, refused)
	}
	// unlink on A: B forgets it too
	if _, e := a.owner.Request("link.remove", map[string]any{"channel_id": chA}); e != nil {
		t.Fatal(e)
	}
	waitFor(t, "B forgets the link", func() bool { return b.app.Store.LinkForChannel(chB) == nil })
}

// A followed list that suddenly names many new people pauses (old bans still count) until the owner accepts.
func TestBanListGrowthPause(t *testing.T) {
	a, b := newEnvSeed(t, 203), newEnvSeed(t, 204)
	ban := func(from, n int) {
		for i := from; i < from+n; i++ {
			k := ed25519.NewKeyFromSeed(hubtest.Seed(byte(i))).Public().(ed25519.PublicKey)
			if err := a.app.Store.Ban(k, "spam", k); err != nil {
				t.Fatal(err)
			}
			a.app.Store.SetBanShared(k, true)
		}
	}
	count := func() (int, string) {
		fs, _ := b.app.Store.BanFollows()
		return len(fs[0].Entries), fs[0].Error
	}
	ban(10, 60) // the first fetch takes everything (the owner chose to follow)
	if _, err := b.app.FollowBanList(a.srv.URL+" "+a.app.FP, "block"); err != nil {
		t.Fatal(err)
	}
	b.app.RefreshBanFollows(context.Background())
	if n, e := count(); n != 60 || e != "" {
		t.Fatalf("first fetch: %d %q", n, e)
	}
	ban(70, 20) // within the day's budget
	b.app.RefreshBanFollows(context.Background())
	if n, _ := count(); n != 80 {
		t.Fatalf("small growth: %d", n)
	}
	ban(90, 31) // 20 + 31 > 50 today: paused, the 80 still count
	b.app.RefreshBanFollows(context.Background())
	n, e := count()
	if n != 80 || !strings.HasPrefix(e, "Paused:") {
		t.Fatalf("not paused: %d %q", n, e)
	}
	if ns := b.app.OwnerNotices(); len(ns) != 1 || !strings.Contains(ns[0].Text, "paused") {
		t.Fatalf("notices %+v", ns)
	}
	fs, _ := b.app.Store.BanFollows()
	b.app.AcceptBanList(context.Background(), fs[0].ID)
	if n, e := count(); n != 111 || e != "" || len(b.app.OwnerNotices()) != 0 {
		t.Fatalf("after accept: %d %q %d notices", n, e, len(b.app.OwnerNotices()))
	}
}
