package apps

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func install(t *testing.T, dir, id, manifest string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, id), 0o755)
	os.WriteFile(filepath.Join(dir, id, "manifest.json"), []byte(manifest), 0o644)
	os.WriteFile(filepath.Join(dir, id, "index.html"), []byte("<h1>hi</h1>"), 0o644)
}

func TestLoadServeFeedsAndDocs(t *testing.T) {
	var hits atomic.Int32
	gh := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.Write([]byte(`[{"tag_name":"v1"}]`)) }))
	defer gh.Close()
	dir := t.TempDir()
	install(t, dir, "news", `{"id":"news","name":"News","feeds":{"releases":{"url":"`+gh.URL+`","every_min":10}},"collections":{"bugs":{"fields":["title","text"],"max_chars":10}}}`)
	install(t, dir, "bad", `{"id":"other","name":"x"}`) // id must match the folder
	install(t, dir, "plain", `{"id":"plain","name":"P","feeds":{"x":{"url":"http://insecure"}}}`)
	a := New(dir)
	a.Client = gh.Client()
	if len(a.List()) != 1+len(Official()) || a.Get("news") == nil {
		t.Fatalf("apps: %v", a.List())
	}
	m := a.Get("news")
	for i := 0; i < 3; i++ {
		d, _, err := a.FeedData(context.Background(), m, "releases")
		if err != nil || !strings.Contains(string(d), "v1") {
			t.Fatal(d, err)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("feed fetched %d times, want 1 (cached)", hits.Load())
	}
	c := m.Collections["bugs"]
	doc, err := c.CleanDoc(json.RawMessage(`{"title":" crash ","text":"","evil":"<script>","extra":5}`))
	if err != nil || doc != `{"title":"crash"}` {
		t.Fatalf("doc %s %v", doc, err)
	}
	if _, err := c.CleanDoc(json.RawMessage(`{"title":"this is way too long"}`)); err == nil {
		t.Error("too long accepted")
	}
	if _, err := c.CleanDoc(json.RawMessage(`{"evil":"x"}`)); err == nil {
		t.Error("empty accepted")
	}
	// Serving: sandbox CSP, no manifest, no traversal.
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	res, _ := http.Get(srv.URL + "/apps/news/")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Security-Policy"), "connect-src 'none'") || !strings.HasPrefix(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("index: %d %v", res.StatusCode, res.Header)
	}
	for _, p := range []string{"/apps/news/manifest.json", "/apps/news/../bad/manifest.json", "/apps/nope/"} {
		if r, _ := http.Get(srv.URL + p); r.StatusCode == 200 {
			t.Errorf("%s served", p)
		}
	}
}

func TestOfficialApps(t *testing.T) {
	a := New(t.TempDir())
	m := a.Get("watch")
	if m == nil || !m.Official || !m.In("voice") || !m.In("channel") || !m.CanEmbed("youtube") || m.StateMax() != 16384 {
		t.Fatalf("watch together not built in: %+v", m)
	}
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	for _, p := range []string{"/apps/watch/", "/apps/watch/app.js", "/apps/watch/decibel-app.js"} {
		res, err := http.Get(srv.URL + p)
		if err != nil || res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("%s: %v %v", p, err, res)
		}
		res.Body.Close()
	}
	if res, _ := http.Get(srv.URL + "/apps/watch/manifest.json"); res.StatusCode != 404 {
		t.Fatal("manifest served")
	}
}

// Official apps carry a copy of the SDK; it must match apps/sdk/decibel-app.js.
func TestOfficialSDKCopies(t *testing.T) {
	want, err := os.ReadFile("../../../apps/sdk/decibel-app.js")
	if err != nil {
		t.Skip("no apps/sdk next to the server")
	}
	for _, m := range Official() {
		got, err := fs.ReadFile(officialFS, "official/"+m.ID+"/decibel-app.js")
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("official/%s/decibel-app.js differs from apps/sdk (cp apps/sdk/decibel-app.js server/internal/apps/official/%s/)", m.ID, m.ID)
		}
	}
}

// The entry page arrives with its scripts and styles inlined (desktop webviews may block the sealed
// frame's sub-requests).
func TestEntryPageInlined(t *testing.T) {
	a := New(t.TempDir())
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	res, err := http.Get(srv.URL + "/apps/watch/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	page := string(b)
	if strings.Contains(page, `src="app.js"`) || strings.Contains(page, `href="style.css"`) || !strings.Contains(page, "<style>") || !strings.Contains(page, "window.decibel") || !strings.Contains(page, "advance(") {
		t.Fatalf("not inlined: %.300s", page)
	}
	if !strings.HasPrefix(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("CSP missing")
	}
}
