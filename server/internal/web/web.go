// Package web mounts the HTTP routes next to the WebSocket endpoint:
// uploads, file serving, the public server label, the setup page, the
// debug page, and the embedded web client.
package web

import (
	"decibel/internal/sound"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/gif"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"decibel/internal/app"
	"decibel/internal/perm"
	"decibel/internal/profile"
	"decibel/internal/proto"
)

type Options struct {
	Dev          bool
	Reachability string // "tailscale" | "direct"
	TLS          string // config.TLS.Source(): "tailscale" | "files" | "self" | "none"
}

const clientCSP = "default-src 'self'; img-src 'self' blob: data: https: http://127.0.0.1:*; media-src 'self' blob: https:; style-src 'self' 'unsafe-inline'; " +
	"script-src 'self' 'wasm-unsafe-eval'; worker-src 'self' blob:; connect-src 'self' wss: https: ws://127.0.0.1:* http://127.0.0.1:*; frame-src https://www.youtube-nocookie.com; frame-ancestors 'none'; base-uri 'none'"

func Mount(a *app.App, client fs.FS, opt Options) {
	m := a.Mux()
	ch := ClientHandler(client)
	m.HandleFunc("/api/upload", cors(func(w http.ResponseWriter, r *http.Request) { handleUpload(a, w, r) }))
	m.HandleFunc("/api/preview/img", cors(func(w http.ResponseWriter, r *http.Request) { handlePreviewImage(a, w, r) }))
	m.HandleFunc("/api/mailbox/blob", cors(func(w http.ResponseWriter, r *http.Request) { handleBlob(a, w, r) }))
	m.HandleFunc("/api/mailbox/blob/", cors(func(w http.ResponseWriter, r *http.Request) { handleBlob(a, w, r) }))
	m.HandleFunc("/api/webhooks/", cors(func(w http.ResponseWriter, r *http.Request) { handleWebhook(a, w, r) }))
	m.HandleFunc("/api/label", cors(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, Label(a, opt)) }))
	// Linked channels: other servers call these (TLS-pinned on their side, secret per link).
	m.HandleFunc("/api/link/", a.LinkHTTP)
	// Shared ban lists: the bans this server's moderators chose to share, signed (other servers follow it).
	m.HandleFunc("/api/banlist", cors(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, a.BanList()) }))
	// Community directories: the signed listing, only when the owner listed the server (else 404).
	m.HandleFunc("/api/listing", cors(func(w http.ResponseWriter, r *http.Request) {
		if l := a.Listing(); l != nil {
			writeJSON(w, 200, l)
			return
		}
		writeJSON(w, 404, map[string]string{"error": "not_listed"})
	}))
	m.HandleFunc("/f/", func(w http.ResponseWriter, r *http.Request) { serveFile(a, w, r) })
	m.Handle("/apps/", a.Apps.Handler())
	m.HandleFunc("/join/", func(w http.ResponseWriter, r *http.Request) {
		if a.C().Server.ServeWebClient { // the hosted web client handles /join links itself
			ch.ServeHTTP(w, r)
			return
		}
		joinPage(a, w, r)
	})
	m.HandleFunc("/setup", func(w http.ResponseWriter, r *http.Request) { setupPage(a, opt, w, r) })
	m.HandleFunc("/debug", func(w http.ResponseWriter, r *http.Request) { debugPage(a, opt, w, r) })
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if a.C().Server.ServeWebClient {
			ch.ServeHTTP(w, r)
			return
		}
		infoPage(a, w, r)
	})
}

// ClientHandler serves only the web client (SPA fallback + CSP). Used by the
// server and by `decibel client`, which runs the client on the user's own device.
func ClientHandler(client fs.FS) http.Handler {
	files := http.FileServer(http.FS(client))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", clientCSP)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(client, p); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/" // SPA fallback
		}
		files.ServeHTTP(w, r)
	})
}

func cors(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, proto.Err(code, msg))
}

// handlePreviewImage proxies a link preview image, so members' IPs never reach the image host.
// The session token comes as a query parameter (images can't send headers).
func handlePreviewImage(a *app.App, w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("t")
	if tok == "" || a.Hub.SessionByToken(tok) == nil {
		writeErr(w, 401, "unauthorized", "connect to the server first")
		return
	}
	if !a.C().Chat.LinkPreviews {
		writeErr(w, 404, "previews_off", "link previews are off")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := a.Previews.Image(ctx, r.URL.Query().Get("u"), w); err != nil {
		writeErr(w, 404, "no_image", "image not available")
	}
}

func handleUpload(a *app.App, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, 405, "method", "POST only")
		return
	}
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s := a.Hub.SessionByToken(tok)
	if tok == "" || s == nil {
		writeErr(w, 401, "unauthorized", "connect to the server first")
		return
	}
	if a.Perms(s.Key(), 0)&perm.ATTACH == 0 || a.Store.TimeoutUntil(s.Key()) > time.Now().UnixMilli() {
		writeErr(w, 403, "forbidden", "you can't upload files on this server right now")
		return
	}
	p := a.C().Profiles
	limit := int64(a.C().Limits.UploadMaxMB) << 20
	switch r.URL.Query().Get("kind") {
	case "avatar", "icon":
		limit = int64(p.AvatarMaxKB) << 10
	case "banner":
		limit = int64(p.BannerMaxKB) << 10
	case "emoji":
		limit = int64(p.EmojiMaxKB) << 10
	case "effect":
		limit = int64(p.EffectAssetsMaxKB) << 10
	case "sound":
		limit = sound.MaxBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit+64<<10)
	f, fh, err := r.FormFile("file")
	if err == nil && fh.Size == 0 {
		f.Close()
		writeErr(w, 400, "empty_file", "the file arrived empty, nothing was uploaded")
		return
	}
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, 413, "too_large", "file is larger than this server allows")
			return
		}
		writeErr(w, 400, "bad_request", "multipart field 'file' required")
		return
	}
	defer f.Close()
	var src io.Reader = f
	// Pictures that animate on profiles and in emoji must not flash (photosensitivity).
	if k := r.URL.Query().Get("kind"); k == "avatar" || k == "icon" || k == "banner" || k == "emoji" || k == "effect" {
		data, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			writeErr(w, 400, "bad_request", "could not read the file")
			return
		}
		if err := profile.CheckAnimation(data); err != nil {
			writeJSON(w, 400, err)
			return
		}
		src = bytes.NewReader(data)
	}
	// Soundboard clips: short, mono WAV at a calm loudness (re-checked here, see internal/sound).
	if r.URL.Query().Get("kind") == "sound" {
		data, err := io.ReadAll(io.LimitReader(src, limit+1))
		if err != nil {
			writeErr(w, 400, "bad_request", "could not read the file")
			return
		}
		if _, err := sound.Check(data); err != nil {
			writeErr(w, 400, "bad_sound", err.Error())
			return
		}
		src = bytes.NewReader(data)
	}
	file, err := a.Files.Put(s.Key(), src, limit)
	if err != nil {
		var pe *proto.Error
		if errors.As(err, &pe) {
			status := 400
			switch pe.Code {
			case "too_large":
				status = 413
			case "storage_full":
				status = 507
			}
			writeJSON(w, status, pe)
			return
		}
		writeErr(w, 500, "internal", "upload failed")
		return
	}
	writeJSON(w, 200, file)
}

var inlineTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "video/mp4", "video/webm",
	"audio/mpeg", "audio/ogg", "audio/wave", "audio/webm", "audio/flac", "application/pdf", "text/plain"}

func serveFile(a *app.App, w http.ResponseWriter, r *http.Request) {
	hash := strings.TrimPrefix(r.URL.Path, "/f/")
	path := a.Files.Path(hash)
	meta := a.Store.File(hash)
	if path == "" || meta == nil {
		http.NotFound(w, r)
		return
	}
	fh, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer fh.Close()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	ct := strings.SplitN(meta.Mime, ";", 2)[0]
	inline := false
	for _, t := range inlineTypes {
		if ct == t {
			inline = true
		}
	}
	// ?still=1: the first frame of an animated GIF (for viewers with reduce motion).
	if ct == "image/gif" && r.URL.Query().Get("still") == "1" {
		big := profile.GIFTooBig(fh)
		fh.Seek(0, io.SeekStart)
		if big {
			// too big to decode safely: serve the file as it is
		} else if g, err := gif.Decode(fh); err == nil {
			h.Set("Content-Type", "image/png")
			png.Encode(w, g)
			return
		}
		fh.Seek(0, io.SeekStart)
	}
	if inline {
		if ct == "text/plain" {
			ct = "text/plain; charset=utf-8"
		}
		h.Set("Content-Type", ct)
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", `attachment; filename="`+hash[:12]+`"`)
	}
	http.ServeContent(w, r, "", fileModTime(fh), fh)
}

// trustedNet: loopback or Tailscale CGNAT range.
func trustedNet(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return ip != nil && (ip.IsLoopback() || cgnat.Contains(ip))
}
