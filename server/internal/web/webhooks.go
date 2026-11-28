package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"decibel/internal/app"
	"decibel/internal/proto"
	"decibel/internal/store"
)

// handleWebhook: POST /api/webhooks/{id}/{token}, Discord's path and JSON. ?wait=true answers
// with the message, otherwise 204 like Discord. Files (multipart) aren't supported yet.
func handleWebhook(a *app.App, w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/webhooks/"), "/"), "/")
	if r.Method != http.MethodPost || len(parts) < 2 {
		writeJSON(w, 405, map[string]any{"message": "POST /api/webhooks/{id}/{token}", "code": 0})
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		writeJSON(w, 400, map[string]any{"message": "file uploads through webhooks are not supported yet", "code": 50006})
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // GitHub payloads can be large
	var p app.WebhookPost
	if len(parts) >= 3 && parts[2] == "github" {
		raw, ok := githubPayload(r.Header.Get("Content-Type"), b)
		if err != nil || !ok {
			writeJSON(w, 400, map[string]any{"message": "not a GitHub payload", "code": 50109})
			return
		}
		gp := githubPost(r.Header.Get("X-GitHub-Event"), raw)
		if gp == nil { // ping and events we don't describe
			w.WriteHeader(204)
			return
		}
		p = *gp
	} else if err != nil || len(b) > 64<<10 || json.Unmarshal(b, &p) != nil {
		writeJSON(w, 400, map[string]any{"message": "body must be JSON", "code": 50109})
		return
	}
	m, err := a.PostWebhook(parts[0], parts[1], &p)
	var pe *proto.Error
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, 404, map[string]any{"message": "Unknown Webhook", "code": 10015})
	case errors.As(err, &pe) && pe.Code == "rate_limited":
		w.Header().Set("Retry-After", "2")
		writeJSON(w, 429, map[string]any{"message": pe.Msg, "retry_after": 2, "global": false})
	case errors.As(err, &pe):
		writeJSON(w, 400, map[string]any{"message": pe.Msg, "code": 50006})
	case err != nil:
		writeJSON(w, 500, map[string]any{"message": "internal error"})
	case r.URL.Query().Get("wait") == "true":
		writeJSON(w, 200, m)
	default:
		w.WriteHeader(204)
	}
}
