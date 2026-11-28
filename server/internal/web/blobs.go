package web

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"

	"decibel/internal/app"
	"decibel/internal/proto"
)

// Encrypted DM attachments.
//   POST /api/mailbox/blob           Authorization: Mailbox <mailbox id>:<token base64url>, body = encrypted bytes
//   GET  /api/mailbox/blob/<id>      Authorization: Bearer <session token> (the mailbox owner)
// The server never sees keys or content; the DM itself carries the blob id + key.
func handleBlob(a *app.App, w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/mailbox/blob"), "/")
	switch {
	case r.Method == http.MethodPost && id == "":
		box, tok, ok := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Mailbox "), ":")
		token, err := base64.RawURLEncoding.DecodeString(tok)
		if !ok || err != nil || box == "" {
			writeErr(w, 401, "refused", "this mailbox doesn't accept your messages")
			return
		}
		bid, n, err := a.PutBlob(box, token, r.Body)
		if err != nil {
			var pe *proto.Error
			if !errors.As(err, &pe) {
				writeErr(w, 500, "internal", "upload failed")
				return
			}
			status := 400
			switch pe.Code {
			case "refused":
				status = 401
			case "too_large":
				status = 413
			case "mailbox_full":
				status = 507
			case "rate_limited":
				status = 429
			case "dm_off":
				status = 403
			}
			writeJSON(w, status, pe)
			return
		}
		writeJSON(w, 200, map[string]any{"id": bid, "size": n})
	case r.Method == http.MethodGet && id != "":
		s := a.Hub.SessionByToken(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if s == nil {
			writeErr(w, 401, "unauthorized", "connect to the server first")
			return
		}
		f, err := a.OpenBlob(s.Key(), id)
		if err != nil {
			writeErr(w, 404, "not_found", "no such attachment (it may have expired)")
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		io.Copy(w, f)
	default:
		writeErr(w, 405, "method", "POST to deposit, GET /<id> to fetch")
	}
}

