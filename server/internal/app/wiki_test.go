package app

import (
	"encoding/json"
	"testing"

	"decibel/internal/perm"
)

// Wiki pages: create/edit need Send, a stale save gets the current page back instead of
// overwriting, history keeps versions, only creator or moderator deletes.
func TestWiki(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	c := e.join(3)
	var ch struct{ Channel struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "wiki", "name": "guide"})), &ch)
	w := ch.Channel.ID
	type page struct {
		ID        int64
		Title     string
		Body      string
		Version   int
		UpdatedBy string `json:"updated_by"`
	}
	var r struct {
		Conflict bool
		Page     page
	}
	json.Unmarshal(mustT(t)(b.Request("wiki.save", map[string]any{"channel_id": w, "title": "Server guide", "body": "# Hi\nBe nice."})), &r)
	pid := r.Page.ID
	if pid == 0 || r.Page.Version != 1 {
		t.Fatalf("create %+v", r)
	}
	_, er := b.Request("wiki.save", map[string]any{"channel_id": w, "title": "", "body": "x"})
	wantErr(t, er, "bad_request")
	// two people edit version 1: the second one gets a conflict and the first one's page
	json.Unmarshal(mustT(t)(c.Request("wiki.save", map[string]any{"id": pid, "title": "Server guide", "body": "Be very nice.", "base_version": 1})), &r)
	if r.Conflict || r.Page.Version != 2 {
		t.Fatalf("first edit %+v", r)
	}
	r = struct {
		Conflict bool
		Page     page
	}{}
	json.Unmarshal(mustT(t)(b.Request("wiki.save", map[string]any{"id": pid, "title": "Server guide", "body": "mine", "base_version": 1})), &r)
	if !r.Conflict || r.Page.Body != "Be very nice." {
		t.Fatalf("stale save should conflict %+v", r)
	}
	var h struct{ Revisions []struct{ Version int } }
	json.Unmarshal(mustT(t)(b.Request("wiki.history", map[string]any{"id": pid})), &h)
	if len(h.Revisions) != 2 || h.Revisions[0].Version != 2 {
		t.Fatalf("history %+v", h)
	}
	var rev struct{ Revision struct{ Body string } }
	json.Unmarshal(mustT(t)(b.Request("wiki.revision", map[string]any{"id": pid, "version": 1})), &rev)
	if rev.Revision.Body != "# Hi\nBe nice." {
		t.Fatalf("old version %+v", rev)
	}
	// read-only wiki: deny Send for everyone
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": w, "role_id": 0, "allow": "0", "deny": u64(perm.SEND)}))
	_, er = c.Request("wiki.save", map[string]any{"id": pid, "title": "x", "body": "y", "base_version": 2})
	wantErr(t, er, "forbidden")
	var l struct{ Pages []page }
	json.Unmarshal(mustT(t)(c.Request("wiki.list", map[string]any{"channel_id": w})), &l)
	if len(l.Pages) != 1 || l.Pages[0].Body != "" {
		t.Fatalf("list %+v", l)
	}
	// c is neither creator nor moderator; b created it
	_, er = c.Request("wiki.delete", map[string]any{"id": pid})
	wantErr(t, er, "forbidden")
	mustT(t)(b.Request("wiki.delete", map[string]any{"id": pid}))
	_, er = b.Request("wiki.get", map[string]any{"id": pid})
	wantErr(t, er, "not_found")
	// not a wiki channel
	_, er = b.Request("wiki.list", map[string]any{"channel_id": e.firstChannel()})
	wantErr(t, er, "not_found")
}
