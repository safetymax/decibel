package app

import (
	"encoding/json"
	"testing"
	"time"
)

type pollView struct {
	Question string
	Options  []struct {
		Text   string
		Count  int
		Tokens []string
	}
	Multi    bool
	ClosesAt int64 `json:"closes_at"`
	Voters   int
}

func TestPollLifecycle(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	var sent struct{ Message struct {
		ID   int64
		Body string
		Poll *pollView
	} }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "poll": map[string]any{"question": " Game tonight? ", "options": []string{"Minecraft", "Valheim", "Nothing"}}})), &sent)
	m := sent.Message
	if m.Body != "Game tonight?" || m.Poll == nil || len(m.Poll.Options) != 3 || m.Poll.Multi {
		t.Fatalf("created %+v", m)
	}
	mustT(t)(b.Request("poll.vote", map[string]any{"message_id": m.ID, "options": []int{1}}))
	// The owner sees the update live.
	raw, ok := e.owner.Next("poll.update", 2*time.Second)
	if !ok {
		t.Fatal("no poll.update")
	}
	var up struct{ Poll pollView }
	json.Unmarshal(raw, &up)
	if up.Poll.Options[1].Count != 1 || up.Poll.Voters != 1 || up.Poll.Options[1].Tokens[0] != tok(b) {
		t.Fatalf("update %+v", up.Poll)
	}
	// Single choice: two answers refused; a new vote replaces the old one; empty takes it back.
	_, er := b.Request("poll.vote", map[string]any{"message_id": m.ID, "options": []int{0, 1}})
	wantErr(t, er, "bad_request")
	var r struct{ Poll pollView }
	json.Unmarshal(mustT(t)(b.Request("poll.vote", map[string]any{"message_id": m.ID, "options": []int{2}})), &r)
	if r.Poll.Options[1].Count != 0 || r.Poll.Options[2].Count != 1 {
		t.Fatalf("replace %+v", r.Poll)
	}
	json.Unmarshal(mustT(t)(b.Request("poll.vote", map[string]any{"message_id": m.ID, "options": []int{}})), &r)
	if r.Poll.Voters != 0 {
		t.Fatalf("retract %+v", r.Poll)
	}
	_, er = b.Request("poll.vote", map[string]any{"message_id": m.ID, "options": []int{7}})
	wantErr(t, er, "bad_request")
	// Only the author (or a moderator) closes it; then voting is refused.
	_, er = b.Request("poll.close", map[string]any{"message_id": m.ID})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("poll.close", map[string]any{"message_id": m.ID}))
	_, er = b.Request("poll.vote", map[string]any{"message_id": m.ID, "options": []int{0}})
	wantErr(t, er, "poll_closed")
	// History carries the poll.
	var h struct{ Messages []struct{ ID int64; Poll *pollView } }
	json.Unmarshal(mustT(t)(b.Request("msg.history", map[string]any{"channel_id": ch})), &h)
	found := false
	for _, x := range h.Messages {
		if x.ID == m.ID && x.Poll != nil && x.Poll.ClosesAt > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("history lacks the poll")
	}
}

func TestPollValidation(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	for _, p := range []map[string]any{
		{"question": "", "options": []string{"a", "b"}},
		{"question": "q", "options": []string{"a"}},
		{"question": "q", "options": []string{"a", "A"}},
		{"question": "q", "options": []string{"a", " "}},
		{"question": "q", "options": []string{"a", "b"}, "hours": 24 * 31},
	} {
		_, er := e.owner.Request("msg.send", map[string]any{"channel_id": ch, "poll": p})
		wantErr(t, er, "bad_request")
	}
	var sent struct{ Message struct{ Poll *pollView } }
	json.Unmarshal(mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "poll": map[string]any{"question": "q", "options": []string{"a", "b", "c"}, "multi": true, "hours": 2}})), &sent)
	if !sent.Message.Poll.Multi || sent.Message.Poll.ClosesAt < time.Now().Add(time.Hour).UnixMilli() {
		t.Fatalf("%+v", sent.Message.Poll)
	}
}
