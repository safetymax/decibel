package app

import (
	"encoding/json"
	"testing"

	"decibel/internal/perm"
)

func TestSearchRespectsVisibilityAndPins(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	r := mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "text", "name": "staff"}))
	var st struct{ Channel struct{ ID int64 } }
	json.Unmarshal(r, &st)
	mustT(t)(e.owner.Request("override.set", map[string]any{"channel_id": st.Channel.ID, "role_id": 0, "allow": "0", "deny": u64(perm.VIEW)}))
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "public diamond news"}))
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": st.Channel.ID, "body": "secret diamond plans"}))
	b := e.join(2)

	var res struct{ Messages []struct{ ID int64; Body string; Pinned bool } }
	json.Unmarshal(mustT(t)(b.Request("msg.search", map[string]any{"query": "diamond"})), &res)
	if len(res.Messages) != 1 || res.Messages[0].Body != "public diamond news" {
		t.Fatalf("member sees %+v", res.Messages)
	}
	json.Unmarshal(mustT(t)(e.owner.Request("msg.search", map[string]any{"query": "diamond"})), &res)
	if len(res.Messages) != 2 {
		t.Fatalf("owner sees %d", len(res.Messages))
	}
	_, er := b.Request("msg.search", map[string]any{"query": ""})
	wantErr(t, er, "bad_request")

	id := res.Messages[1].ID // the public one (older)
	_, er = b.Request("pin.set", map[string]any{"id": id, "pinned": true})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("pin.set", map[string]any{"id": id, "pinned": true}))
	json.Unmarshal(mustT(t)(b.Request("pin.list", map[string]any{"channel_id": ch})), &res)
	if len(res.Messages) != 1 || !res.Messages[0].Pinned {
		t.Fatalf("pins %+v", res.Messages)
	}
	_, er = b.Request("pin.list", map[string]any{"channel_id": st.Channel.ID})
	wantErr(t, er, "forbidden")
}
