package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"decibel/internal/msgsig"
)

func TestSignedMessages(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	b := e.join(2)
	f := msgsig.Fields{FP: e.app.FP, Channel: ch, Nonce: "00112233445566778899aabbccddeeff", At: time.Now().UnixMilli(), Body: "hello <@everyone>"}
	// b can't mention everyone: the server turns it into plain text, so b's client signs that form
	f.Body = "hello @everyone"
	var sent struct {
		Message struct {
			ID  int64
			Sig string
		}
		Sig string
	}
	sent.Message.Sig, sent.Sig = "", ""
	json.Unmarshal(mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "hello <@everyone>  ", "sig": msgsig.Sign(b.Key, f)})), &sent)
	if sent.Message.Sig == "" || sent.Sig != "" {
		t.Fatalf("good signature not kept: %+v", sent)
	}
	h := string(mustT(t)(e.owner.Request("msg.history", map[string]any{"channel_id": ch})))
	if !strings.Contains(h, sent.Message.Sig) {
		t.Fatal("history lacks the signature")
	}
	// a signature over other text is dropped (stored unsigned, the sender is told)
	g := f
	g.Body = "something else"
	sent.Message.Sig, sent.Sig = "", ""
	json.Unmarshal(mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "hi", "sig": msgsig.Sign(b.Key, g)})), &sent)
	if sent.Message.Sig != "" || sent.Sig != "dropped" {
		t.Fatalf("bad signature kept: %+v", sent)
	}
	// someone else's signature doesn't count
	sent.Message.Sig, sent.Sig = "", ""
	json.Unmarshal(mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "hello @everyone", "sig": msgsig.Sign(e.owner.Key, f)})), &sent)
	if sent.Message.Sig != "" {
		t.Fatal("another key's signature kept")
	}
	// an edit drops the old signature; a signed edit keeps its own
	sent.Message.Sig, sent.Sig = "", ""
	json.Unmarshal(mustT(t)(b.Request("msg.send", map[string]any{"channel_id": ch, "body": "hello @everyone", "sig": msgsig.Sign(b.Key, f)})), &sent)
	id := sent.Message.ID
	mustT(t)(b.Request("msg.edit", map[string]any{"id": id, "body": "edited"}))
	if m, _ := e.app.Store.Message(id); m.Sig != "" {
		t.Fatal("old signature survived an unsigned edit")
	}
	ed := f
	ed.Edit, ed.Body = true, "edited again"
	mustT(t)(b.Request("msg.edit", map[string]any{"id": id, "body": "edited again", "sig": msgsig.Sign(b.Key, ed)}))
	m, _ := e.app.Store.Message(id)
	if !e.app.checkSig(m.AuthorKey, m.Sig, m, true) {
		t.Fatal("signed edit not kept")
	}
	// scheduled messages carry their signature out
	sf := f
	sf.Body = "later"
	mustT(t)(b.Request("scheduled.create", map[string]any{"channel_id": ch, "body": "later", "send_at": time.Now().Add(2 * time.Minute).UnixMilli(), "sig": msgsig.Sign(b.Key, sf)}))
	e.app.SendDue(time.Now().Add(3 * time.Minute))
	ms, _ := e.app.Store.History(ch, 1<<62, 10)
	if ms[0].Body != "later" || ms[0].Sig == "" {
		t.Fatalf("scheduled message lost its signature: %+v", ms[0])
	}
}
