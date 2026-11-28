package preview

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAllowedIP(t *testing.T) {
	for ip, want := range map[string]bool{"8.8.8.8": true, "127.0.0.1": false, "10.1.2.3": false, "192.168.1.1": false, "100.64.0.5": false,
		"169.254.169.254": false, "::1": false, "fd00::1": false, "2606:4700::1111": true, "0.0.0.0": false} {
		if AllowedIP(net.ParseIP(ip)) != want {
			t.Errorf("%s: want %v", ip, want)
		}
	}
}

func TestParse(t *testing.T) {
	doc := `<html><head><title>Fallback</title><meta property="og:title" content="Creeper &amp; Co">
	<meta name="description" content="  A   farm
	tour "><meta property="og:image" content="/img/x.png"><meta property="og:site_name" content='Blocks'></head></html>`
	base, _ := url.Parse("https://example.com/post/1")
	p := &Preview{}
	parse(doc, base, p)
	if p.Title != "Creeper & Co" || p.Description != "A farm tour" || p.Image != "https://example.com/img/x.png" || p.Site != "Blocks" {
		t.Fatalf("%+v", p)
	}
}

func TestRefusesLocalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<title>secret admin page</title>`))
	}))
	defer srv.Close()
	f := New()
	if _, err := f.Get(context.Background(), srv.URL); err == nil {
		t.Fatal("fetched a loopback address")
	}
	if _, err := CheckURL("file:///etc/passwd"); err == nil {
		t.Fatal("file URL accepted")
	}
	if _, err := CheckURL("https://user:pw@example.com/"); err == nil {
		t.Fatal("credentials accepted")
	}
}

func TestYouTube(t *testing.T) {
	for raw, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=43s": "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?t=1m2s":               "dQw4w9WgXcQ",
		"https://m.youtube.com/shorts/abcdefghijk":          "abcdefghijk",
		"https://music.youtube.com/watch?v=dQw4w9WgXcQ":     "dQw4w9WgXcQ",
		"https://www.youtube.com/embed/dQw4w9WgXcQ":         "dQw4w9WgXcQ",
		"https://www.youtube.com/channel/UCxyz":             "",
		"https://youtu.be/short":                            "",
		"https://notyoutube.com/watch?v=dQw4w9WgXcQ":        "",
	} {
		u, _ := url.Parse(raw)
		if got := YouTubeID(u); got != want {
			t.Errorf("%s: got %q want %q", raw, got, want)
		}
	}
	for raw, want := range map[string]int{"https://youtu.be/x?t=43s": 43, "https://youtu.be/x?t=1m2s": 62, "https://youtu.be/x?t=1h0m5s": 3605, "https://y/?start=90": 90, "https://y/?t=abc": 0} {
		u, _ := url.Parse(raw)
		if got := startSeconds(u); got != want {
			t.Errorf("%s: got %d want %d", raw, got, want)
		}
	}
	// oEmbed answer -> preview with title, channel, thumbnail and the video id.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Query().Get("url"), "dQw4w9WgXcQ") {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"title":"Never Gonna Give You Up","author_name":"Rick Astley","thumbnail_url":"https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"}`))
	}))
	defer srv.Close()
	old := oembedBase
	oembedBase = srv.URL
	defer func() { oembedBase = old }()
	f := &Fetcher{Client: srv.Client(), MaxPage: 1 << 20, TTL: time.Hour, cache: map[string]entry{}}
	p, err := f.Get(context.Background(), "https://youtu.be/dQw4w9WgXcQ?t=43")
	if err != nil || p.Video == nil || p.Video.ID != "dQw4w9WgXcQ" || p.Video.Start != 43 || p.Title != "Never Gonna Give You Up" || p.Description != "Rick Astley" || p.Site != "YouTube" {
		t.Fatalf("preview %+v %v", p, err)
	}
}
