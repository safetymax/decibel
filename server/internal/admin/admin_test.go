package admin

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"decibel/internal/backup"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"decibel/internal/app"
	"decibel/internal/config"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/store"
	"decibel/internal/update"
)

type env struct {
	t     *testing.T
	a     *app.App
	p     *Panel
	srv   *httptest.Server
	owner ed25519.PrivateKey
}

func newEnv(t *testing.T) *env {
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Server.DataDir = dir
	cfg.Voice.Enabled = false
	st, err := store.Open(filepath.Join(dir, "decibel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	a, err := app.New(cfg, filepath.Join(dir, "decibel.toml"), st, key)
	if err != nil {
		t.Fatal(err)
	}
	_, owner, _ := ed25519.GenerateKey(rand.Reader)
	if err := st.AddMember(owner.Public().(ed25519.PublicKey), true); err != nil {
		t.Fatal(err)
	}
	ring := NewLogRing(10)
	ring.Write([]byte("hello log\n"))
	p := New(a, "test", ring, "self")
	p.Health.Sample()
	m := http.NewServeMux()
	p.Mount(m)
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return &env{t: t, a: a, p: p, srv: srv, owner: owner}
}

func (e *env) client() *http.Client {
	j, _ := cookiejar.New(nil)
	return &http.Client{Jar: j}
}

func (e *env) post(c *http.Client, path string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", e.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("X-Decibel-Admin", "1")
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) get(c *http.Client, path string) (int, map[string]any) {
	res, err := c.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) signed(k ed25519.PrivateKey, expires time.Time, nonce string) map[string]any {
	sig := ed25519.Sign(k, LoginMessage(e.a.FP, expires.UnixMilli(), nonce))
	return map[string]any{"token": ident.AccountToken(k.Public().(ed25519.PublicKey)), "expires": expires.UnixMilli(), "nonce": nonce, "sig": base64.RawURLEncoding.EncodeToString(sig)}
}

func TestLinkCodeSignInOnce(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	if code, _ := e.get(c, "/admin/api/overview"); code != 401 {
		t.Fatalf("overview without session: %d", code)
	}
	path, err := NewLinkCode(e.a.Store)
	if err != nil {
		t.Fatal(err)
	}
	code := strings.TrimPrefix(path, "/admin/#code=")
	if st, out := e.post(c, "/admin/api/login", map[string]any{"code": "wrong"}); st != 401 {
		t.Fatalf("wrong code: %d %v", st, out)
	}
	if st, out := e.post(c, "/admin/api/login", map[string]any{"code": code}); st != 200 {
		t.Fatalf("login: %d %v", st, out)
	}
	st, ov := e.get(c, "/admin/api/overview")
	if st != 200 || ov["members"].(float64) != 1 || ov["version"] != "test" {
		t.Fatalf("overview: %d %v", st, ov)
	}
	// One use only.
	if st, _ := e.post(e.client(), "/admin/api/login", map[string]any{"code": code}); st != 401 {
		t.Fatalf("code reused: %d", st)
	}
	_, logs := e.get(c, "/admin/api/logs")
	if l := logs["lines"].([]any); len(l) != 1 || l[0] != "hello log" {
		t.Fatalf("logs %v", logs)
	}
	if st, _ := e.get(c, "/admin/api/health?range=day"); st != 200 {
		t.Fatalf("health %d", st)
	}
	// Writes need the header (simple CSRF guard).
	b, _ := json.Marshal(map[string]any{"uses": 1, "hours": 1})
	res, _ := c.Post(e.srv.URL+"/admin/api/invites/create", "application/json", bytes.NewReader(b))
	if res.StatusCode != 403 {
		t.Fatalf("no header: %d", res.StatusCode)
	}
	st, inv := e.post(c, "/admin/api/invites/create", map[string]any{"uses": 1, "hours": 1})
	if st != 200 || !strings.Contains(inv["link"].(string), inv["code"].(string)) {
		t.Fatalf("invite %d %v", st, inv)
	}
	_, list := e.get(c, "/admin/api/invites")
	if n := len(list["invites"].([]any)); n != 1 {
		t.Fatalf("invites %d", n)
	}
	e.post(c, "/admin/api/invites/delete", map[string]any{"code": inv["code"]})
	_, list = e.get(c, "/admin/api/invites")
	if n := len(list["invites"].([]any)); n != 0 {
		t.Fatalf("after delete %d", n)
	}
	e.post(c, "/admin/api/logout", map[string]any{})
	if st, _ := e.get(c, "/admin/api/overview"); st != 401 {
		t.Fatalf("after logout %d", st)
	}
}

func TestSignedLogin(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	nonce := "0123456789abcdef0123"
	if st, out := e.post(c, "/admin/api/login", e.signed(e.owner, time.Now().Add(time.Minute), nonce)); st != 200 {
		t.Fatalf("owner login %d %v", st, out)
	}
	if st, _ := e.get(c, "/admin/api/overview"); st != 200 {
		t.Fatal("owner session")
	}
	// Replay of the same link.
	if st, _ := e.post(e.client(), "/admin/api/login", e.signed(e.owner, time.Now().Add(time.Minute), nonce)); st != 401 {
		t.Fatalf("replay %d", st)
	}
	// Expired, too far in the future, a stranger, a wrong key.
	if st, _ := e.post(e.client(), "/admin/api/login", e.signed(e.owner, time.Now().Add(-time.Second), "aaaaaaaaaaaaaaaaaaaa")); st != 401 {
		t.Fatalf("expired %d", st)
	}
	if st, _ := e.post(e.client(), "/admin/api/login", e.signed(e.owner, time.Now().Add(time.Hour), "bbbbbbbbbbbbbbbbbbbb")); st != 401 {
		t.Fatalf("long-lived %d", st)
	}
	_, stranger, _ := ed25519.GenerateKey(rand.Reader)
	if st, _ := e.post(e.client(), "/admin/api/login", e.signed(stranger, time.Now().Add(time.Minute), "cccccccccccccccccccc")); st != 403 {
		t.Fatalf("stranger %d", st)
	}
	bad := e.signed(stranger, time.Now().Add(time.Minute), "dddddddddddddddddddd")
	bad["token"] = ident.AccountToken(e.owner.Public().(ed25519.PublicKey))
	if st, _ := e.post(e.client(), "/admin/api/login", bad); st != 401 {
		t.Fatalf("forged %d", st)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	last := 0
	for i := 0; i < 12; i++ {
		last, _ = e.post(c, "/admin/api/login", map[string]any{"code": "nope"})
	}
	if last != 429 {
		t.Fatalf("after 12 wrong codes: %d", last)
	}
}

func TestPanelPageHeaders(t *testing.T) {
	e := newEnv(t)
	res, err := http.Get(e.srv.URL + "/admin/")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("page %d %v", res.StatusCode, res.Header)
	}
}

func TestLogRingKeepsLastLines(t *testing.T) {
	r := NewLogRing(3)
	r.Write([]byte("a\nb\nc"))
	r.Write([]byte("d\ne\n"))
	if got := strings.Join(r.Lines(), ","); got != "b,cd,e" {
		t.Fatalf("got %s", got)
	}
}

// The panel's copy of the brand tokens must match brand/tokens.css (copy it again when the brand changes).
func TestTokensMatchBrand(t *testing.T) {
	want, err := os.ReadFile("../../../brand/tokens.css")
	if err != nil {
		t.Skip("brand/tokens.css not found")
	}
	got, _ := uiFS.ReadFile("ui/tokens.css")
	if !bytes.Equal(want, got) {
		t.Fatal("server/internal/admin/ui/tokens.css differs from brand/tokens.css: cp brand/tokens.css server/internal/admin/ui/")
	}
}

// The panel's host notice must match the one the installers show.
func TestHostNoticeMatchesInstaller(t *testing.T) {
	want, err := os.ReadFile("../../../tools/server-install/HOST-NOTICE.txt")
	if err != nil {
		t.Skip("tools/server-install/HOST-NOTICE.txt not found")
	}
	got, _ := uiFS.ReadFile("ui/host-notice.txt")
	if !bytes.Equal(want, got) {
		t.Fatal("ui/host-notice.txt differs: cp tools/server-install/HOST-NOTICE.txt server/internal/admin/ui/host-notice.txt")
	}
}

func TestHostNoticeAck(t *testing.T) {
	e := newEnv(t)
	c := e.signedIn()
	_, ov := e.get(c, "/admin/api/overview")
	if ov["host_notice_ack"] != false {
		t.Fatalf("want unconfirmed notice, got %s", ov)
	}
	if st, _ := e.post(c, "/admin/api/host-notice/ack", map[string]any{}); st != 200 {
		t.Fatalf("ack status %d", st)
	}
	_, ov = e.get(c, "/admin/api/overview")
	if ov["host_notice_ack"] != true {
		t.Fatalf("want confirmed notice, got %s", ov)
	}
}

func (e *env) signedIn() *http.Client {
	c := e.client()
	path, _ := NewLinkCode(e.a.Store)
	if st, _ := e.post(c, "/admin/api/login", map[string]any{"code": strings.TrimPrefix(path, "/admin/#code=")}); st != 200 {
		e.t.Fatal("login")
	}
	return c
}

func TestBackups(t *testing.T) {
	e := newEnv(t)
	c := e.signedIn()
	st, out := e.post(c, "/admin/api/backups/create", map[string]any{})
	if st != 200 {
		t.Fatalf("create %d %v", st, out)
	}
	name := out["name"].(string)
	_, list := e.get(c, "/admin/api/backups")
	if n := len(list["backups"].([]any)); n != 1 {
		t.Fatalf("list %d", n)
	}
	res, _ := c.Get(e.srv.URL + "/admin/api/backups/download?name=" + name)
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["decibel.db"] || !names["README.txt"] {
		t.Fatalf("zip has %v", names)
	}
	// the panel's backup moves the server: decibel restore puts it in a new folder (same key)
	zp := filepath.Join(t.TempDir(), name)
	os.WriteFile(zp, body, 0o600)
	into := t.TempDir()
	if _, err := backup.Restore(zp, into, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(into, "data", "decibel.db")); err != nil {
		t.Fatal("restored backup has no database")
	}
	if res, _ := c.Get(e.srv.URL + "/admin/api/backups/download?name=../decibel.db"); res.StatusCode != 400 {
		t.Fatalf("traversal %d", res.StatusCode)
	}
	// Keep only 2.
	e.post(c, "/admin/api/backups/settings", map[string]any{"keep": 2})
	for i := 0; i < 3; i++ {
		time.Sleep(1100 * time.Millisecond) // names are per second
		e.post(c, "/admin/api/backups/create", map[string]any{})
	}
	_, list = e.get(c, "/admin/api/backups")
	if n := len(list["backups"].([]any)); n != 2 {
		t.Fatalf("after pruning %d", n)
	}
	e.post(c, "/admin/api/backups/delete", map[string]any{"name": list["backups"].([]any)[0].(map[string]any)["name"]})
	_, list = e.get(c, "/admin/api/backups")
	if n := len(list["backups"].([]any)); n != 1 {
		t.Fatalf("after delete %d", n)
	}
}

func TestStorageAndSettings(t *testing.T) {
	e := newEnv(t)
	c := e.signedIn()
	if st, out := e.post(c, "/admin/api/storage/set", map[string]any{"message_days": 90}); st != 200 {
		t.Fatalf("storage set %d %v", st, out)
	}
	if e.a.C().Retention.MessageDays != 90 {
		t.Fatal("retention not applied")
	}
	_, s := e.get(c, "/admin/api/storage")
	if s["message_days"].(float64) != 90 || s["db"].(float64) <= 0 {
		t.Fatalf("storage %v", s)
	}
	if st, _ := e.post(c, "/admin/api/storage/cleanup", map[string]any{}); st != 200 {
		t.Fatal("cleanup")
	}
	st, out := e.post(c, "/admin/api/settings/set", map[string]any{"name": "Friday Club", "port_mapping": false})
	if st != 200 || out["restart"] != true || e.a.C().Server.Name != "Friday Club" {
		t.Fatalf("settings %d %v %q", st, out, e.a.C().Server.Name)
	}
	if st, _ := e.post(c, "/admin/api/settings/set", map[string]any{"bogus": 1}); st != 400 {
		t.Fatal("unknown key accepted")
	}
	if st, _ := e.post(c, "/admin/api/settings/set", map[string]any{"name": ""}); st != 400 {
		t.Fatal("empty name accepted")
	}
}

func TestNonOwnerAdminCantChangeNetwork(t *testing.T) {
	e := newEnv(t)
	// A member with Manage server (not the owner) signs in from the app.
	_, mod, _ := ed25519.GenerateKey(rand.Reader)
	pub := mod.Public().(ed25519.PublicKey)
	e.a.Store.AddMember(pub, false)
	id, _ := e.a.Store.CreateRole("Admins", "", 5)
	e.a.Store.UpdateRole(store.Role{ID: id, Name: "Admins", Position: 5, Perms: perm.MANAGE_SERVER})
	e.a.Store.AssignRole(pub, id, true)
	c := e.client()
	if st, out := e.post(c, "/admin/api/login", e.signed(mod, time.Now().Add(time.Minute), "eeeeeeeeeeeeeeeeeeee")); st != 200 {
		t.Fatalf("mod login %d %v", st, out)
	}
	if st, _ := e.post(c, "/admin/api/settings/set", map[string]any{"name": "Mods rule"}); st != 200 {
		t.Fatal("name change refused")
	}
	if st, _ := e.post(c, "/admin/api/settings/set", map[string]any{"listen": "0.0.0.0:9999"}); st != 400 {
		t.Fatal("non-owner changed the listen address")
	}
}

func TestSessionSurvivesRestart(t *testing.T) {
	e := newEnv(t)
	c := e.signedIn()
	// A new Panel on the same database = the server after a restart.
	p2 := New(e.a, "test", nil, "self")
	m := http.NewServeMux()
	p2.Mount(m)
	srv2 := httptest.NewServer(m)
	defer srv2.Close()
	u, _ := url.Parse(e.srv.URL)
	u2, _ := url.Parse(srv2.URL)
	c.Jar.SetCookies(u2, c.Jar.Cookies(&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/admin/"}))
	res, err := c.Get(srv2.URL + "/admin/api/overview")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("after restart: %v %v", err, res.StatusCode)
	}
	if strings.Contains(e.a.Store.Meta("admin_sessions"), c.Jar.Cookies(&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/admin/"})[0].Value) {
		t.Fatal("raw session id stored")
	}
}

func TestUpdateFlow(t *testing.T) {
	e := newEnv(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	bin := []byte("new server")
	sum := sha256.Sum256(bin)
	mux := http.NewServeMux()
	rel := httptest.NewServer(mux)
	defer rel.Close()
	m := update.Manifest{Version: "9.9.9", Notes: "Faster voice", Files: map[string]update.File{update.Platform(): {URL: rel.URL + "/bin", SHA256: hex.EncodeToString(sum[:])}}}
	signed, _ := update.Sign(m, priv)
	mux.HandleFunc("/m", func(w http.ResponseWriter, r *http.Request) { w.Write(signed) })
	mux.HandleFunc("/bin", func(w http.ResponseWriter, r *http.Request) { w.Write(bin) })
	exe := filepath.Join(t.TempDir(), "decibel")
	os.WriteFile(exe, []byte("old server"), 0o755)
	restarted := make(chan bool, 1)
	e.p.Updater = &update.Client{URL: rel.URL + "/m", Pub: pub}
	e.p.Exe = exe
	e.p.Restart = func() { restarted <- true }
	c := e.signedIn()
	if st, _ := e.post(c, "/admin/api/update/install", map[string]any{}); st != 400 {
		t.Fatalf("install before check: %d", st)
	}
	_, u := e.get(c, "/admin/api/update")
	if u["newer"] != true || u["latest"] != "9.9.9" || u["can_install"] != true {
		t.Fatalf("check %v", u)
	}
	if st, out := e.post(c, "/admin/api/update/install", map[string]any{}); st != 200 {
		t.Fatalf("install %d %v", st, out)
	}
	select {
	case <-restarted:
	case <-time.After(3 * time.Second):
		t.Fatal("no restart")
	}
	if b, _ := os.ReadFile(exe); string(b) != "new server" {
		t.Fatal("binary not replaced")
	}
}

// Only the owner sets moved_to, and only to a host:port.
func TestMovedTo(t *testing.T) {
	e := newEnv(t)
	c := e.signedIn()
	if st, out := e.post(c, "/admin/api/settings/set", map[string]any{"moved_to": "not an address"}); st != 400 {
		t.Fatalf("bad address accepted: %d %v", st, out)
	}
	if st, _ := e.post(c, "/admin/api/settings/set", map[string]any{"moved_to": "new.example.org:7700"}); st != 200 {
		t.Fatal("owner could not set moved_to")
	}
	if e.a.C().Server.MovedTo != "new.example.org:7700" {
		t.Fatal("not saved")
	}
}

func TestDiskNotice(t *testing.T) {
	if l, _, _ := diskNotice(50<<30, 100<<30); l != "" {
		t.Fatal("plenty of space flagged")
	}
	if l, txt, where := diskNotice(1<<30, 100<<30); l != "warn" || where != "storage" || !strings.Contains(txt, "1.0 GB left") {
		t.Fatalf("1 GB free: %q %q", l, txt)
	}
	if l, _, _ := diskNotice(3<<30, 100<<30); l != "warn" { // 3 % of the disk
		t.Fatal("3 % free not flagged")
	}
	if l, _, _ := diskNotice(0, 0); l != "" {
		t.Fatal("unknown disk flagged")
	}
}

func TestLocalListenerHostCheck(t *testing.T) {
	for h, want := range map[string]bool{"127.0.0.1:7701": true, "localhost:7701": true, "[::1]:7701": true, "LOCALHOST.": true, "evil.example:7701": false, "192.168.1.5:7701": false, "": false} {
		if LocalHost(h) != want {
			t.Errorf("LocalHost(%q) = %v", h, !want)
		}
	}
}
