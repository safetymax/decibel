// Package apps: host-installed app channels (M4b-lite). An app is a folder in <data>/apps/<id>/ with a
// manifest.json and static files. Clients show it in a sandboxed frame; the page can't reach the
// network itself (CSP connect-src 'none') and talks to Decibel only through the client's bridge:
// feeds (URLs the SERVER fetches and caches, chosen by the host in the manifest) and collections
// (small records members add, e.g. bug reports).
package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
var nameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

type Feed struct {
	URL      string `json:"url"`
	EveryMin int    `json:"every_min"`
}

type Collection struct {
	// Fields members fill in (strings); everything else in a submitted record is dropped.
	Fields   []string `json:"fields"`
	MaxChars int      `json:"max_chars"`
	PerDay   int      `json:"per_day"`
}

type Manifest struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Entry       string                `json:"entry"`
	Feeds       map[string]Feed       `json:"feeds"`
	Collections map[string]Collection `json:"collections"`
	// Contexts: where the app can run: "channel" (an app channel) and/or "voice" (an activity in a voice room).
	Contexts []string `json:"contexts"`
	// Embeds: media the client may play for the app (bridge player.*). Only "youtube" exists.
	Embeds []string `json:"embeds"`
	// State: the app keeps live shared state (bridge state.get/set); MaxBytes caps it (default and max 16384).
	State *struct {
		MaxBytes int `json:"max_bytes"`
	} `json:"state"`
	// Live: the app sees who has it open (viewers) and can send signals to them (nothing stored).
	Live bool `json:"live"`
	// Log: append-only entries (whiteboard strokes, game moves); MaxEntries caps them (default 20000).
	Log *struct {
		MaxEntries int `json:"max_entries"`
	} `json:"log"`
	Dir string `json:"-"`
	// Official: shipped inside the server (internal/apps/official); a host folder with the same id replaces it.
	Official bool              `json:"-"`
	files    http.FileSystem   `json:"-"`
}

// Public is what clients see in the app list.
func (m *Manifest) Public() map[string]any {
	return map[string]any{"id": m.ID, "name": m.Name, "description": m.Description, "contexts": m.Contexts, "embeds": m.Embeds, "official": m.Official, "live": m.Live, "log": m.LogMax() > 0}
}

// In reports whether the app runs in a context ("channel" or "voice").
func (m *Manifest) In(ctx string) bool {
	for _, c := range m.Contexts {
		if c == ctx {
			return true
		}
	}
	return false
}

// Embeds reports whether the app may play a kind of media ("youtube").
func (m *Manifest) CanEmbed(kind string) bool {
	for _, e := range m.Embeds {
		if e == kind {
			return true
		}
	}
	return false
}

// LogMax is the most log entries the app may keep (0 = no log).
func (m *Manifest) LogMax() int {
	if m.Log == nil {
		return 0
	}
	if m.Log.MaxEntries <= 0 || m.Log.MaxEntries > 20000 {
		return 20000
	}
	return m.Log.MaxEntries
}

// StateMax is the most bytes of live state the app may keep (0 = the app keeps no state).
func (m *Manifest) StateMax() int {
	if m.State == nil {
		return 0
	}
	if m.State.MaxBytes <= 0 || m.State.MaxBytes > 16384 {
		return 16384
	}
	return m.State.MaxBytes
}

type cached struct {
	at   time.Time
	data json.RawMessage
	err  string
}

type Apps struct {
	Dir    string
	Client *http.Client
	mu     sync.Mutex
	list   map[string]*Manifest
	loaded time.Time
	feeds  map[string]*cached
	fetch  sync.Mutex
}

func New(dir string) *Apps {
	return &Apps{Dir: dir, Client: &http.Client{Timeout: 15 * time.Second}, feeds: map[string]*cached{}}
}

// Load reads every manifest (cheap; re-read at most every 10 s so hosts can add apps while running).
func (a *Apps) Load() map[string]*Manifest {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.list != nil && time.Since(a.loaded) < 10*time.Second {
		return a.list
	}
	out := map[string]*Manifest{}
	for _, m := range Official() {
		out[m.ID] = m
	}
	ents, _ := os.ReadDir(a.Dir)
	for _, e := range ents {
		if !e.IsDir() || !idRE.MatchString(e.Name()) {
			continue
		}
		m, err := readManifest(filepath.Join(a.Dir, e.Name()))
		if err != nil || m.ID != e.Name() {
			continue
		}
		out[m.ID] = m
	}
	a.list, a.loaded = out, time.Now()
	return out
}

func readManifest(dir string) (*Manifest, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	m.Dir = dir
	m.files = http.Dir(dir)
	return &m, nil
}

func (m *Manifest) check() error {
	if !idRE.MatchString(m.ID) || strings.TrimSpace(m.Name) == "" || utf8.RuneCountInString(m.Name) > 64 {
		return errors.New("manifest: id (a-z, 0-9, -) and name are required")
	}
	if m.Entry == "" {
		m.Entry = "index.html"
	}
	if len(m.Contexts) == 0 {
		m.Contexts = []string{"channel"}
	}
	for _, c := range m.Contexts {
		if c != "channel" && c != "voice" {
			return fmt.Errorf("manifest: unknown context %q (channel, voice)", c)
		}
	}
	for _, e := range m.Embeds {
		if e != "youtube" {
			return fmt.Errorf("manifest: unknown embed %q (youtube)", e)
		}
	}
	for n, f := range m.Feeds {
		if !nameRE.MatchString(n) || !strings.HasPrefix(f.URL, "https://") {
			return fmt.Errorf("manifest: feed %q needs a name and an https url", n)
		}
	}
	for n, c := range m.Collections {
		if !nameRE.MatchString(n) || len(c.Fields) == 0 || len(c.Fields) > 8 {
			return fmt.Errorf("manifest: collection %q needs 1..8 fields", n)
		}
	}
	return nil
}

func (a *Apps) Get(id string) *Manifest { return a.Load()[id] }

// List returns the installed apps, sorted by name.
func (a *Apps) List() []*Manifest {
	var out []*Manifest
	for _, m := range a.Load() {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// FeedData returns a feed's cached JSON, fetching it when older than every_min (default 10, min 2).
func (a *Apps) FeedData(ctx context.Context, m *Manifest, name string) (json.RawMessage, time.Time, error) {
	f, ok := m.Feeds[name]
	if !ok {
		return nil, time.Time{}, errors.New("no such feed")
	}
	every := time.Duration(max(2, f.EveryMin)) * time.Minute
	if f.EveryMin == 0 {
		every = 10 * time.Minute
	}
	key := m.ID + "/" + name
	a.fetch.Lock()
	defer a.fetch.Unlock()
	c := a.feeds[key]
	if c != nil && time.Since(c.at) < every && (c.err == "" || time.Since(c.at) < time.Minute) {
		if c.data == nil {
			return nil, c.at, errors.New(c.err)
		}
		return c.data, c.at, nil
	}
	data, err := a.get(ctx, f.URL)
	if err != nil {
		if c != nil && c.data != nil { // keep showing the last good copy
			c.err = err.Error()
			return c.data, c.at, nil
		}
		a.feeds[key] = &cached{at: time.Now(), err: err.Error()}
		return nil, time.Now(), err
	}
	a.feeds[key] = &cached{at: time.Now(), data: data}
	return data, time.Now(), nil
}

func (a *Apps) get(ctx context.Context, url string) (json.RawMessage, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "decibel-server")
	res, err := a.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("feed answered %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 2<<20 || !json.Valid(b) {
		return nil, errors.New("feed is not JSON or too large")
	}
	return b, nil
}

// CleanDoc keeps only the collection's fields as trimmed strings within limits.
func (c Collection) CleanDoc(raw json.RawMessage) (string, error) {
	var in map[string]any
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", errors.New("record must be an object")
	}
	maxc := c.MaxChars
	if maxc <= 0 || maxc > 4000 {
		maxc = 2000
	}
	out := map[string]string{}
	for _, f := range c.Fields {
		s, _ := in[f].(string)
		s = strings.TrimSpace(s)
		if utf8.RuneCountInString(s) > maxc {
			return "", fmt.Errorf("%s is longer than %d characters", f, maxc)
		}
		if s != "" {
			out[f] = s
		}
	}
	if len(out) == 0 {
		return "", errors.New("the record is empty")
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

// Handler serves app files. Pages are sandboxed: no same origin, no network of their own.
func (a *Apps) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/apps/")
		id, path, _ := strings.Cut(rest, "/")
		m := a.Get(id)
		if m == nil || path == "manifest.json" {
			http.NotFound(w, r)
			return
		}
		if path == "" {
			path = m.Entry
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; media-src 'self'; connect-src 'none'; form-action 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "cross-origin")
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Cache-Control", "no-cache")
		if path == m.Entry && strings.HasSuffix(path, ".html") {
			// The entry page comes with its local scripts and styles inlined: some desktop webviews block the
			// sealed frame's own sub-requests (they carry Origin: null), so one response must be enough.
			if page, err := inlinePage(m.files, path); err == nil {
				h.Set("Content-Type", "text/html; charset=utf-8")
				w.Write(page)
				return
			}
		}
		f, err := m.files.Open("/" + path) // http.Dir / http.FS clean the path: no way out of the app folder
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil || fi.IsDir() {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
	})
}

var (
	scriptTag = regexp.MustCompile(`<script\s+src="([A-Za-z0-9_./-]+\.js)"\s*>\s*</script>`)
	styleTag  = regexp.MustCompile(`<link\s+rel="stylesheet"\s+href="([A-Za-z0-9_./-]+\.css)"\s*/?>`)
)

// inlinePage returns an app page with its local <script src> and stylesheet <link>s replaced by their content.
func inlinePage(fsys http.FileSystem, path string) ([]byte, error) {
	read := func(name string) ([]byte, error) {
		if strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
			return nil, errors.New("not a local file")
		}
		dir := ""
		if i := strings.LastIndex(path, "/"); i >= 0 {
			dir = path[:i+1]
		}
		f, err := fsys.Open("/" + dir + name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, 2<<20))
	}
	page, err := read(path)
	if err != nil {
		return nil, err
	}
	safe := func(b []byte, closing string) []byte { // never let file content end the tag early
		return []byte(strings.ReplaceAll(string(b), closing, `<\`+closing[1:]))
	}
	page = scriptTag.ReplaceAllFunc(page, func(tag []byte) []byte {
		b, err := read(string(scriptTag.FindSubmatch(tag)[1]))
		if err != nil {
			return tag
		}
		return append(append([]byte("<script>"), safe(b, "</script")...), "</script>"...)
	})
	page = styleTag.ReplaceAllFunc(page, func(tag []byte) []byte {
		b, err := read(string(styleTag.FindSubmatch(tag)[1]))
		if err != nil {
			return tag
		}
		return append(append([]byte("<style>"), safe(b, "</style")...), "</style>"...)
	})
	return page, nil
}
