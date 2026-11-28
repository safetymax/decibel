package app

import (
	"encoding/json"
	"testing"
)

func TestChannelReorderAndParents(t *testing.T) {
	e := newEnv(t)
	var cat, vc, tc struct{ Channel struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "category", "name": "Games"})), &cat)
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "voice", "name": "Raid", "parent_id": cat.Channel.ID})), &vc)
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "text", "name": "plans"})), &tc)
	ch, _ := e.app.Store.Channel(vc.Channel.ID)
	if ch.ParentID == nil || *ch.ParentID != cat.Channel.ID {
		t.Fatal("voice channel not in its category")
	}
	_, er := e.owner.Request("channel.create", map[string]any{"kind": "text", "name": "x", "parent_id": tc.Channel.ID})
	wantErr(t, er, "bad_request") // parent must be a category
	mustT(t)(e.owner.Request("channel.reorder", map[string]any{"items": []map[string]any{
		{"id": tc.Channel.ID, "parent_id": cat.Channel.ID, "position": 0},
		{"id": vc.Channel.ID, "parent_id": cat.Channel.ID, "position": 1},
	}}))
	ch, _ = e.app.Store.Channel(tc.Channel.ID)
	if ch.ParentID == nil || *ch.ParentID != cat.Channel.ID || ch.Position != 0 {
		t.Fatalf("reorder not applied: %+v", ch)
	}
	b := e.join(2)
	_, er = b.Request("channel.reorder", map[string]any{"items": []map[string]any{}})
	wantErr(t, er, "forbidden")
}
