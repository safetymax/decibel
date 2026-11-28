// Package preview fetches link previews on the server, so clients never contact linked sites
// (their IP addresses stay private). Only public addresses are fetched (no SSRF into the host's
// network), pages are size- and time-limited, and images are proxied through the server.
package preview

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Preview struct {
	URL         string `json:"url"`
	Site        string `json:"site,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"` // original image URL; clients load it through the image proxy
	// Video: the link is a video the client may offer to play (after a click, from the provider).
	Video *Video `json:"video,omitempty"`
}

type Video struct {
	Provider string `json:"provider"` // "youtube"
	ID       string `json:"id"`
	Start    int    `json:"start,omitempty"` // seconds
}

type entry struct {
	p   *Preview
	err error
	at  time.Time
}

type Fetcher struct {
	Client   *http.Client
	MaxPage  int64
	MaxImage int64
	TTL      time.Duration

	mu    sync.Mutex
	cache map[string]entry
	order []string
}

// AllowedIP reports whether ip is a public address we may fetch from.
func AllowedIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		switch {
		case v4[0] == 100 && v4[1]&0xc0 == 64: // 100.64.0.0/10 carrier-grade NAT and Tailscale
			return false
		case v4[0] == 0, v4[0] >= 240, v4[0] == 192 && v4[1] == 0 && v4[2] == 0, v4[0] == 198 && (v4[1] == 18 || v4[1] == 19):
			return false
		}
	}
	return true
}

var errBlocked = errors.New("address not allowed")

// New makes a fetcher whose connections may only reach public addresses (checked at connect time,
// so DNS tricks and redirects can't reach the host's own network).
func New() *Fetcher {
	d := &net.Dialer{Timeout: 4 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if !AllowedIP(net.ParseIP(host)) {
			return errBlocked
		}
		return nil
	}}
	tr := &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 5 * time.Second,
		MaxIdleConns: 20, IdleConnTimeout: 30 * time.Second, Proxy: nil}
	c := &http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return errors.New("bad redirect")
		}
		return nil
	}}
	return &Fetcher{Client: c, MaxPage: 512 << 10, MaxImage: 4 << 20, TTL: time.Hour, cache: map[string]entry{}}
}

// CheckURL accepts only absolute http(s) URLs without credentials.
func CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || len(raw) > 2048 {
		return nil, errors.New("not a web link")
	}
	return u, nil
}

const ua = "Mozilla/5.0 (compatible; DecibelLinkPreview/1.0)"

// Get returns a (cached) preview.
func (f *Fetcher) Get(ctx context.Context, raw string) (*Preview, error) {
	u, err := CheckURL(raw)
	if err != nil {
		return nil, err
	}
	key := u.String()
	f.mu.Lock()
	if e, ok := f.cache[key]; ok && time.Since(e.at) < f.TTL {
		f.mu.Unlock()
		return e.p, e.err
	}
	f.mu.Unlock()
	p, err := f.fetch(ctx, u)
	f.mu.Lock()
	f.cache[key] = entry{p, err, time.Now()}
	f.order = append(f.order, key)
	for len(f.order) > 1000 {
		delete(f.cache, f.order[0])
		f.order = f.order[1:]
	}
	f.mu.Unlock()
	return p, err
}

func (f *Fetcher) fetch(ctx context.Context, u *url.URL) (*Preview, error) {
	if id := YouTubeID(u); id != "" {
		return f.youtube(ctx, u, id)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	res, err := f.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	ct := res.Header.Get("Content-Type")
	p := &Preview{URL: u.String(), Site: res.Request.URL.Hostname()}
	if strings.HasPrefix(ct, "image/") {
		p.Image = res.Request.URL.String()
		return p, nil
	}
	if !strings.Contains(ct, "html") {
		return nil, errors.New("not a page")
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, f.MaxPage))
	parse(string(b), res.Request.URL, p)
	if p.Title == "" && p.Description == "" && p.Image == "" {
		return nil, errors.New("nothing to show")
	}
	return p, nil
}

var (
	metaRE  = regexp.MustCompile(`(?is)<meta\s[^>]*>`)
	attrRE  = regexp.MustCompile(`(?is)([a-z:_-]+)\s*=\s*("([^"]*)"|'([^']*)')`)
	titleRE = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

func clean(s string, max int) string {
	s = strings.Join(strings.Fields(html.UnescapeString(s)), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max-1]) + "…"
	}
	return s
}

func parse(doc string, base *url.URL, p *Preview) {
	meta := map[string]string{}
	for _, m := range metaRE.FindAllString(doc, 200) {
		a := map[string]string{}
		for _, kv := range attrRE.FindAllStringSubmatch(m, -1) {
			v := kv[3]
			if v == "" {
				v = kv[4]
			}
			a[strings.ToLower(kv[1])] = v
		}
		k := a["property"]
		if k == "" {
			k = a["name"]
		}
		if k != "" && a["content"] != "" {
			if _, seen := meta[strings.ToLower(k)]; !seen {
				meta[strings.ToLower(k)] = a["content"]
			}
		}
	}
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := meta[k]; v != "" {
				return v
			}
		}
		return ""
	}
	p.Title = clean(first("og:title", "twitter:title"), 200)
	if p.Title == "" {
		if m := titleRE.FindStringSubmatch(doc); m != nil {
			p.Title = clean(m[1], 200)
		}
	}
	p.Description = clean(first("og:description", "twitter:description", "description"), 300)
	if s := first("og:site_name"); s != "" {
		p.Site = clean(s, 80)
	}
	if img := first("og:image", "og:image:url", "twitter:image"); img != "" {
		if iu, err := base.Parse(strings.TrimSpace(img)); err == nil && (iu.Scheme == "http" || iu.Scheme == "https") {
			p.Image = iu.String()
		}
	}
}

// Image streams an image through the server (size- and type-limited).
func (f *Fetcher) Image(ctx context.Context, raw string, w http.ResponseWriter) error {
	u, err := CheckURL(raw)
	if err != nil {
		return err
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	req.Header.Set("User-Agent", ua)
	res, err := f.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	ct := res.Header.Get("Content-Type")
	if res.StatusCode != 200 || !regexp.MustCompile(`^image/(png|jpeg|gif|webp|avif)`).MatchString(ct) {
		return errors.New("not an image")
	}
	if res.ContentLength > f.MaxImage {
		return errors.New("image too large")
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	_, err = io.Copy(w, io.LimitReader(res.Body, f.MaxImage))
	return err
}
