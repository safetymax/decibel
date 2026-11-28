// Package admin is the browser admin panel (/admin): the hosting side of a server (health, load,
// reachability, invites, logs, later storage, backups, updates). Sign-in only with a one-time link:
// signed by an admin's key in the Decibel app, or a code from `decibel admin-link` on the server
// machine. Sessions live in memory. See docs/superpowers/specs/2026-11-25-host-kit-design.md.
package admin

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"decibel/internal/app"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/store"
	"decibel/internal/update"
)

//go:embed ui
var uiFS embed.FS

const (
	cookieName  = "decibel_admin"
	sessionLife = 12 * time.Hour
	linkLife    = 10 * time.Minute
	signedLife  = 2 * time.Minute
)

type session struct {
	key ed25519.PublicKey // nil = signed in with a link code (someone on the server machine)
	exp time.Time
}

// Panel serves the admin panel for one server.
type Panel struct {
	A *app.App
	// DiscordAPI/DiscordCDN override Discord's addresses (tests); empty = the real ones.
	DiscordAPI, DiscordCDN string
	// Container: runs in Docker; updates come from a new image, not from the panel.
	Container bool
	Version   string
	Started   time.Time
	Logs      *LogRing
	Health    *Sampler
	// TLS is how the server gets its certificate ("self", "files", "tailscale", "none").
	TLS string
	// Music is the built-in music bot (set by main; nil = not available in this build).
	Music MusicBot
	// Helper is the built-in helper bot (nil = not in this build).
	Helper interface{ Status() map[string]any }
	// Restart restarts the server process (set by main; nil = the button explains instead).
	Restart func()
	// Updater + Exe: self-update (nil Updater = the real releases repo).
	Updater   *update.Client
	Exe       string
	lastCheck *update.Manifest

	backupMu sync.Mutex

	mu       sync.Mutex
	dJob     *discordJob
	sessions map[string]session
	nonces   map[string]time.Time
	fails    map[string][]time.Time
}

func New(a *app.App, version string, logs *LogRing, tls string) *Panel {
	p := &Panel{A: a, Version: version, Started: time.Now(), Logs: logs, TLS: tls,
		sessions: map[string]session{}, nonces: map[string]time.Time{}, fails: map[string][]time.Time{}}
	p.Health = NewSampler(a.C().Server.DataDir, runtime.NumCPU(), p.counts)
	p.loadSessions()
	return p
}

// Sessions survive a restart (the panel's Restart and Update buttons): kept in the database by the
// hash of their id, so the database never holds a usable cookie.
func hashID(sid string) string { h := sha256.Sum256([]byte(sid)); return hex.EncodeToString(h[:]) }

type storedSession struct {
	Key string `json:"key,omitempty"`
	Exp int64  `json:"exp"`
}

func (p *Panel) saveSessions() {
	out := map[string]storedSession{}
	for id, s := range p.sessions {
		st := storedSession{Exp: s.exp.UnixMilli()}
		if s.key != nil {
			st.Key = hex.EncodeToString(s.key)
		}
		out[id] = st
	}
	b, _ := json.Marshal(out)
	p.A.Store.SetMeta("admin_sessions", string(b))
}

func (p *Panel) loadSessions() {
	var in map[string]storedSession
	if json.Unmarshal([]byte(p.A.Store.Meta("admin_sessions")), &in) != nil {
		return
	}
	for id, st := range in {
		s := session{exp: time.UnixMilli(st.Exp)}
		if st.Key != "" {
			k, err := hex.DecodeString(st.Key)
			if err != nil || len(k) != ed25519.PublicKeySize {
				continue
			}
			s.key = k
		}
		if time.Now().Before(s.exp) {
			p.sessions[id] = s
		}
	}
}

// Mount adds /admin to a mux (the server's own, and the local plain-HTTP one).
func (p *Panel) Mount(m *http.ServeMux) {
	ui, _ := fs.Sub(uiFS, "ui")
	files := http.FileServer(http.FS(ui))
	m.HandleFunc("/admin", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/admin/", http.StatusFound) })
	m.Handle("/admin/", secure(http.StripPrefix("/admin/", files)))
	api := map[string]func(http.ResponseWriter, *http.Request, session){
		"overview": p.overview, "health": p.health, "invites": p.invites, "invites/create": p.inviteCreate,
		"invites/delete": p.inviteDelete, "logs": p.logs, "reach": p.reach, "logout": p.logout,
		"storage": p.storage, "storage/set": p.storageSet, "storage/cleanup": p.cleanup,
		"backups": p.backups, "backups/create": p.backupCreate, "backups/download": p.backupDownload, "backups/delete": p.backupDelete, "backups/settings": p.backupSettings,
		"settings": p.settings, "settings/set": p.settingsSet, "restart": p.restart,
		"update": p.updateCheck, "update/install": p.updateInstall, "host-notice/ack": p.hostNoticeAck,
		"discord/preview": p.discordPreview, "discord/apply": p.discordApply, "discord/bot": p.discordBot, "discord/status": p.discordStatus, "discord/cancel": p.discordCancel,
		"directory": p.directoryStatus, "directory/set": p.directorySet, "banlists": p.banFollows, "banlists/set": p.banFollowSet,
		"musicbot": p.musicStatus, "musicbot/set": p.musicSet, "musicbot/update": p.musicUpdate,
		"helperbot": p.helperStatus, "helperbot/set": p.helperSet,
	}
	m.HandleFunc("/admin/api/login", func(w http.ResponseWriter, r *http.Request) { p.login(w, r) })
	m.HandleFunc("/admin/api/me", func(w http.ResponseWriter, r *http.Request) { p.me(w, r) })
	for name, h := range api {
		h := h
		m.HandleFunc("/admin/api/"+name, func(w http.ResponseWriter, r *http.Request) {
			s, ok := p.session(r)
			if !ok {
				jsonErr(w, 401, "Please sign in again: open the admin panel from the Decibel app, or run `decibel admin-link` on the server.")
				return
			}
			if r.Method != http.MethodGet && r.Header.Get("X-Decibel-Admin") != "1" {
				jsonErr(w, 403, "missing header")
				return
			}
			h(w, r, s)
		})
	}
}

// LocalHandler serves only the panel, for the plain-HTTP listener on this machine.
func (p *Panel) LocalHandler() http.Handler {
	m := http.NewServeMux()
	p.Mount(m)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/admin/", http.StatusFound) })
	// A second wall against DNS rebinding: only requests addressed to this machine by name or loopback IP.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !LocalHost(r.Host) {
			http.Error(w, "this address is only for this computer", http.StatusMisdirectedRequest)
			return
		}
		m.ServeHTTP(w, r)
	})
}

// LocalHost: a Host header for the local listener (localhost or a loopback IP, any port).
func LocalHost(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.TrimSuffix(strings.Trim(h, "[]"), ".")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func secure(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

// ---- sign-in ----

// NewLinkCode makes a one-time sign-in code (stored hashed, so `decibel admin-link` in another
// process can create it for the running server). Returns the path to open.
func NewLinkCode(st *store.Store) (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(code))
	if err := st.SetMeta("admin_link", hex.EncodeToString(h[:])+"|"+strconv.FormatInt(time.Now().Add(linkLife).UnixMilli(), 10)); err != nil {
		return "", err
	}
	return "/admin/#code=" + code, nil
}

// LoginMessage is what the app signs for a sign-in link to this server.
func LoginMessage(fp string, expiresMs int64, nonce string) []byte {
	return []byte(fmt.Sprintf("decibel-admin-login\n%s\n%d\n%s", fp, expiresMs, nonce))
}

func (p *Panel) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	ip := clientIP(r)
	if p.tooMany(ip) {
		jsonErr(w, 429, "Too many tries. Wait a minute.")
		return
	}
	var req struct {
		Code    string `json:"code"`
		Token   string `json:"token"`
		Expires int64  `json:"expires"`
		Nonce   string `json:"nonce"`
		Sig     string `json:"sig"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	var s session
	switch {
	case req.Code != "":
		if !p.useCode(req.Code) {
			p.fail(ip)
			jsonErr(w, 401, "This sign-in link is used up or too old. Make a new one.")
			return
		}
	case req.Token != "":
		k, err := ident.ParseAccountToken(req.Token)
		sig, err2 := base64.RawURLEncoding.DecodeString(req.Sig)
		now := time.Now().UnixMilli()
		if err != nil || err2 != nil || req.Expires < now || req.Expires > now+signedLife.Milliseconds() || len(req.Nonce) < 16 || len(req.Nonce) > 64 ||
			!ed25519.Verify(k, LoginMessage(p.A.FP, req.Expires, req.Nonce), sig) {
			p.fail(ip)
			jsonErr(w, 401, "This sign-in link is not valid or too old. Open the admin panel from the app again.")
			return
		}
		if !p.isAdmin(k) {
			jsonErr(w, 403, "Only the owner and people with Manage server can open the admin panel.")
			return
		}
		p.mu.Lock()
		if _, used := p.nonces[req.Nonce]; used {
			p.mu.Unlock()
			jsonErr(w, 401, "This sign-in link was already used. Open the admin panel from the app again.")
			return
		}
		p.nonces[req.Nonce] = time.Now().Add(signedLife)
		p.mu.Unlock()
		s.key = k
	default:
		jsonErr(w, 400, "bad request")
		return
	}
	s.exp = time.Now().Add(sessionLife)
	id := make([]byte, 32)
	rand.Read(id)
	sid := base64.RawURLEncoding.EncodeToString(id)
	p.mu.Lock()
	p.gc()
	p.sessions[hashID(sid)] = s
	p.saveSessions()
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: sid, Path: "/admin/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife.Seconds())})
	who := "someone on the server computer"
	if s.key != nil {
		who = ident.AccountToken(s.key)
	}
	p.A.Store.Audit(p.actor(s), "admin.login", "", who)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) useCode(code string) bool {
	v := p.A.Store.Meta("admin_link")
	hashHex, expS, ok := strings.Cut(v, "|")
	if !ok {
		return false
	}
	exp, _ := strconv.ParseInt(expS, 10, 64)
	h := sha256.Sum256([]byte(code))
	if time.Now().UnixMilli() > exp || subtle.ConstantTimeCompare([]byte(hex.EncodeToString(h[:])), []byte(hashHex)) != 1 {
		return false
	}
	p.A.Store.SetMeta("admin_link", "") // one use
	return true
}

func (p *Panel) isAdmin(k ed25519.PublicKey) bool {
	return p.A.Store.IsOwner(k) || p.A.Perms(k, 0)&perm.MANAGE_SERVER != 0
}

func (p *Panel) session(r *http.Request) (session, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return session{}, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	id := hashID(c.Value)
	s, ok := p.sessions[id]
	if !ok || time.Now().After(s.exp) {
		delete(p.sessions, id)
		return session{}, false
	}
	// Someone who lost Manage server since signing in is out.
	if s.key != nil && !p.isAdmin(s.key) {
		delete(p.sessions, id)
		p.saveSessions()
		return session{}, false
	}
	return s, true
}

func (p *Panel) logout(w http.ResponseWriter, r *http.Request, _ session) {
	if c, err := r.Cookie(cookieName); err == nil {
		p.mu.Lock()
		delete(p.sessions, hashID(c.Value))
		p.saveSessions()
		p.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/admin/", MaxAge: -1})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) me(w http.ResponseWriter, r *http.Request) {
	s, ok := p.session(r)
	out := map[string]any{"signed_in": ok, "server": p.A.C().Server.Name}
	if ok && s.key != nil {
		out["token"] = ident.AccountToken(s.key)
	}
	writeJSON(w, 200, out)
}

func (p *Panel) gc() {
	now := time.Now()
	for k, s := range p.sessions {
		if now.After(s.exp) {
			delete(p.sessions, k)
		}
	}
	for k, t := range p.nonces {
		if now.After(t) {
			delete(p.nonces, k)
		}
	}
}

func (p *Panel) tooMany(ip string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	cut := time.Now().Add(-time.Minute)
	keep := p.fails[ip][:0]
	for _, t := range p.fails[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	p.fails[ip] = keep
	return len(keep) >= 10
}

func (p *Panel) fail(ip string) {
	p.mu.Lock()
	p.fails[ip] = append(p.fails[ip], time.Now())
	p.mu.Unlock()
}

func (p *Panel) actor(s session) ed25519.PublicKey {
	if s.key != nil {
		return s.key
	}
	return p.A.Key.Public().(ed25519.PublicKey)
}

// ---- data ----

func (p *Panel) counts() (online, voice int) {
	seen := map[string]bool{}
	for _, s := range p.A.Hub.Sessions() {
		seen[string(s.Key())] = true
	}
	online = len(seen)
	if p.A.Voice != nil {
		chs, _ := p.A.Store.Channels()
		for _, c := range chs {
			if c.Kind == "voice" {
				voice += len(p.A.Voice.Participants(c.ID))
			}
		}
	}
	return
}

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

func (p *Panel) overview(w http.ResponseWriter, r *http.Request, s session) {
	c := p.A.C()
	members, _ := p.A.Store.Members()
	online, voice := p.counts()
	streams := 0
	if p.A.Voice != nil {
		streams = len(p.A.Voice.ScreenStats())
	}
	var today int
	inv, _ := p.A.Store.Invites()
	invites := len(inv)
	y, mo, d := time.Now().Date()
	midnight := time.Date(y, mo, d, 0, 0, 0, 0, time.Local).UnixMilli()
	p.A.Store.DB.QueryRow(`SELECT count(*) FROM messages WHERE created_at >= ? AND deleted=0`, midnight).Scan(&today)
	var dbBytes int64
	for _, f := range []string{"decibel.db", "decibel.db-wal"} {
		if st, err := os.Stat(filepath.Join(c.Server.DataDir, f)); err == nil {
			dbBytes += st.Size()
		}
	}
	latest := p.Health.Latest()
	_, sys := p.Health.Series(false)
	out := map[string]any{
		"name": c.Server.Name, "description": c.Server.Description, "version": p.Version, "started": p.Started.UnixMilli(),
		"fingerprint": ident.FormatFingerprint(p.A.FP), "invite_link_example": p.A.InviteLink(""), "tls": p.TLS,
		"members": len(members), "online": online, "voice": voice, "streams": streams, "messages_today": today,
		"storage": map[string]any{"db": dbBytes, "files": p.A.Store.FilesTotal(), "data_dir": dirSize(c.Server.DataDir), "disk_free": sys.DiskFreeB, "disk_total": sys.DiskTotalB},
		"cpu":     latest.MachineCPU, "proc_cpu": latest.ProcCPU, "mem_used_pct": latest.MemUsedPct, "proc_mem": latest.ProcMem,
		"voice_enabled": c.Voice.Enabled && p.A.Voice != nil, "owner_claimed": p.A.Store.HasOwner(), "os": runtime.GOOS + "/" + runtime.GOARCH,
		"host_notice_ack": p.A.Store.Meta("host_notice_ack") != "", "invites": invites,
	}
	// Before anyone owns the server, the first-setup link is shown here (signed-in sessions only).
	if code := p.A.Guard.EnsureSetupCode(); code != "" {
		out["setup_link"] = p.A.InviteLink("") + "&s=" + code
	}
	writeJSON(w, 200, out)
}

// hostNoticeAck records that the host read the host notice (ui/host-notice.txt: they run and
// moderate this server themselves). Shown on the Overview until confirmed once.
func (p *Panel) hostNoticeAck(w http.ResponseWriter, r *http.Request, _ session) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "POST only")
		return
	}
	if err := p.A.Store.SetMeta("host_notice_ack", time.Now().UTC().Format(time.RFC3339)); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) health(w http.ResponseWriter, r *http.Request, _ session) {
	pts, sys := p.Health.Series(r.URL.Query().Get("range") == "day")
	writeJSON(w, 200, map[string]any{"points": pts, "mem_total": sys.MemTotalB, "disk_free": sys.DiskFreeB, "disk_total": sys.DiskTotalB, "cores": runtime.NumCPU()})
}

func (p *Panel) invites(w http.ResponseWriter, r *http.Request, _ session) {
	list, err := p.A.Store.Invites()
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	out := []map[string]any{}
	now := time.Now().UnixMilli()
	for _, i := range list {
		usable := (i.MaxUses == 0 || i.Uses < i.MaxUses) && (i.ExpiresAt == 0 || i.ExpiresAt > now)
		out = append(out, map[string]any{"code": i.Code, "uses": i.Uses, "max_uses": i.MaxUses, "expires_at": i.ExpiresAt, "usable": usable, "link": p.A.InviteLink(i.Code)})
	}
	writeJSON(w, 200, map[string]any{"invites": out})
}

func (p *Panel) inviteCreate(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Uses  int `json:"uses"`
		Hours int `json:"hours"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil || req.Uses < 0 || req.Uses > 1000 || req.Hours < 0 || req.Hours > 24*365 {
		jsonErr(w, 400, "bad request")
		return
	}
	var exp int64
	if req.Hours > 0 {
		exp = time.Now().Add(time.Duration(req.Hours) * time.Hour).UnixMilli()
	}
	code, err := p.A.Guard.CreateInvite(p.actor(s), req.Uses, exp, nil)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	p.A.Store.Audit(p.actor(s), "invite.create", code, fmt.Sprintf("admin panel, max_uses=%d", req.Uses))
	writeJSON(w, 200, map[string]any{"code": code, "link": p.A.InviteLink(code)})
}

func (p *Panel) inviteDelete(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil || req.Code == "" {
		jsonErr(w, 400, "bad request")
		return
	}
	if err := p.A.Store.DeleteInvite(req.Code); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	p.A.Store.Audit(p.actor(s), "invite.delete", req.Code, "admin panel")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) logs(w http.ResponseWriter, r *http.Request, _ session) {
	lines := []string{}
	if p.Logs != nil {
		lines = p.Logs.Lines()
	}
	writeJSON(w, 200, map[string]any{"lines": lines})
}

func (p *Panel) reach(w http.ResponseWriter, r *http.Request, _ session) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, 200, p.A.Reach(ctx))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// ---- Updates: only when the host asks (opening the page or pressing the button) ----

func (p *Panel) updater() *update.Client {
	if p.Updater != nil {
		return p.Updater
	}
	return &update.Client{}
}

func (p *Panel) updateCheck(w http.ResponseWriter, r *http.Request, _ session) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	out := map[string]any{"current": p.Version, "platform": update.Platform()}
	m, err := p.updater().Latest(ctx)
	if err != nil {
		out["error"] = "Couldn't check for updates: " + err.Error()
		writeJSON(w, 200, out)
		return
	}
	p.mu.Lock()
	p.lastCheck = m
	p.mu.Unlock()
	_, has := m.Files[update.Platform()]
	out["latest"] = m.Version
	out["notes"] = m.Notes
	out["date"] = m.Date
	out["newer"] = update.Newer(m.Version, p.Version)
	out["has_build"] = has
	out["can_install"] = p.Exe != "" && p.Restart != nil
	out["container"] = p.Container
	writeJSON(w, 200, out)
}

func (p *Panel) updateInstall(w http.ResponseWriter, r *http.Request, s session) {
	if !p.owner(s) {
		jsonErr(w, 403, "Only the owner can update the server.")
		return
	}
	p.mu.Lock()
	m := p.lastCheck
	p.mu.Unlock()
	if m == nil || !update.Newer(m.Version, p.Version) {
		jsonErr(w, 400, "Check for updates first.")
		return
	}
	if p.Exe == "" || p.Restart == nil {
		jsonErr(w, 501, "This server can't update itself. Download the new version from the releases page.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if err := p.updater().Install(ctx, m, p.Exe); err != nil {
		jsonErr(w, 500, "The update failed, nothing was changed: "+err.Error())
		return
	}
	p.A.Store.Audit(p.actor(s), "server.update", m.Version, "from "+p.Version)
	fmt.Fprintf(p.logOut(), "update: installed %s (was %s), restarting\n", m.Version, p.Version)
	writeJSON(w, 200, map[string]any{"ok": true, "version": m.Version})
	go func() {
		time.Sleep(300 * time.Millisecond)
		p.Restart()
	}()
}
