package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAppChannel(t *testing.T) {
	e := newEnv(t)
	dir := filepath.Join(e.app.C().Server.DataDir, "apps", "devnews")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"id":"devnews","name":"Dev News","collections":{"bugs":{"fields":["title","text"],"per_day":2}}}`), 0o644)
	if _, err := e.owner.Request("channel.create", map[string]any{"kind": "app", "name": "x", "app": "missing"}); err == nil {
		t.Fatal("missing app accepted")
	}
	var out struct{ Channel struct{ ID int64; App string } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "app", "name": "dev-news", "app": "devnews"})), &out)
	if out.Channel.App != "devnews" {
		t.Fatalf("channel %+v", out.Channel)
	}
	ch := out.Channel.ID
	b := e.join(2)
	if _, err := b.Request("apps.list", nil); err == nil {
		t.Error("members can list installable apps")
	}
	for i := 0; i < 2; i++ {
		mustT(t)(b.Request("app.add", map[string]any{"channel_id": ch, "collection": "bugs", "doc": map[string]any{"title": "crash", "text": "on start"}}))
	}
	_, er := b.Request("app.add", map[string]any{"channel_id": ch, "collection": "bugs", "doc": map[string]any{"title": "third"}})
	wantErr(t, er, "rate_limited")
	_, er = b.Request("app.add", map[string]any{"channel_id": ch, "collection": "nope", "doc": map[string]any{"title": "x"}})
	wantErr(t, er, "not_found")
	var list struct{ Items []struct{ Author string; Doc map[string]string } }
	json.Unmarshal(mustT(t)(e.owner.Request("app.list", map[string]any{"channel_id": ch, "collection": "bugs"})), &list)
	if len(list.Items) != 2 || list.Items[0].Author != tok(b) || list.Items[0].Doc["title"] != "crash" {
		t.Fatalf("list %+v", list)
	}
	// A text channel is not an app channel.
	_, er = e.owner.Request("app.list", map[string]any{"channel_id": e.firstChannel(), "collection": "bugs"})
	wantErr(t, er, "not_found")
}
