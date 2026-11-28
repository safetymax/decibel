package app

import (
	"context"
	"encoding/json"
	"time"

	"decibel/internal/hub"
	"decibel/internal/proto"
)

var previewLimit boxLimiter

// linkPreview returns a preview for a link (fetched by the server, cached for an hour).
func (a *App) linkPreview(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		URL string `json:"url"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if !a.C().Chat.LinkPreviews {
		return nil, proto.Err("previews_off", "link previews are off on this server")
	}
	if !previewLimit.allow("p:" + string(s.Key())) {
		return nil, &proto.Error{Code: "rate_limited", Msg: "too many previews", RetryMs: 10000}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	p, err := a.Previews.Get(ctx, req.URL)
	if err != nil {
		return map[string]any{"preview": nil}, nil
	}
	return map[string]any{"preview": p}, nil
}
