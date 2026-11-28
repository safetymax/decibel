package app

import (
	"crypto/sha256"
	"encoding/json"
	"testing"
	"time"

	"decibel/internal/hub/hubtest"
	"decibel/internal/proto"
)

func TestMailboxCourierDeliversSealed(t *testing.T) {
	e := newEnv(t)
	bob := e.join(2)
	tok := []byte("friend-token-for-alice")
	h := sha256.Sum256(tok)
	var box struct{ ID string }
	json.Unmarshal(mustT(t)(bob.Request("mailbox.open", map[string]any{"kind": "friend", "token_hash": proto.B64(h[:])})), &box)

	// A courier: throwaway key, not a member.
	c, er := hubtest.DialCourier(t, e.srv.URL, hubtest.Seed(77))
	if er != nil {
		t.Fatal(er)
	}
	_, er = c.Request("msg.history", map[string]any{"channel_id": 1})
	wantErr(t, er, "forbidden")
	_, er = c.Request("mailbox.deposit", map[string]any{"mailbox_id": box.ID, "token": proto.B64("wrong"), "msg_id": "m1", "body": proto.B64("sealed")})
	wantErr(t, er, "refused")
	mustT(t)(c.Request("mailbox.deposit", map[string]any{"mailbox_id": box.ID, "token": proto.B64(tok), "msg_id": "m1", "body": proto.B64("sealed")}))
	if _, ok := bob.Next("mailbox.new", 2*time.Second); !ok {
		t.Fatal("no live push to the owner")
	}
	var f struct{ Envelopes []struct{ ID int64; Body proto.B64 } }
	json.Unmarshal(mustT(t)(bob.Request("mailbox.fetch", map[string]any{})), &f)
	if len(f.Envelopes) != 1 || string(f.Envelopes[0].Body) != "sealed" {
		t.Fatalf("fetch %+v", f)
	}
	mustT(t)(bob.Request("mailbox.ack", map[string]any{"ids": []int64{f.Envelopes[0].ID}}))
	json.Unmarshal(mustT(t)(bob.Request("mailbox.fetch", map[string]any{})), &f)
	if len(f.Envelopes) != 0 {
		t.Fatal("ack did not remove")
	}
	// Pre-keys through the courier.
	mustT(t)(bob.Request("mailbox.keys.put", map[string]any{"keys": []map[string]any{{"device": "d1", "key_id": "1", "key": proto.B64("otk")}}}))
	var k struct{ Keys []struct{ Key []byte } }
	json.Unmarshal(mustT(t)(c.Request("mailbox.keys.take", map[string]any{"mailbox_id": box.ID, "token": proto.B64(tok)})), &k)
	if len(k.Keys) != 1 {
		t.Fatalf("keys %+v", k)
	}
	// Closing the mailbox blocks the friend at the server.
	mustT(t)(bob.Request("mailbox.close", map[string]any{"id": box.ID}))
	_, er = c.Request("mailbox.deposit", map[string]any{"mailbox_id": box.ID, "token": proto.B64(tok), "msg_id": "m2", "body": proto.B64("x")})
	wantErr(t, er, "refused")
}

func TestCourierRefusedWhenMailboxesOff(t *testing.T) {
	e := newEnv(t)
	c := *e.app.C()
	c.DM.Mailboxes = false
	e.app.cfg.Store(&c)
	if _, er := hubtest.DialCourier(t, e.srv.URL, hubtest.Seed(78)); er == nil || er.Code != "dm_off" {
		t.Fatalf("courier admitted: %v", er)
	}
}

func TestFriendRequestViaSharedServer(t *testing.T) {
	e := newEnv(t)
	alice, bob := e.join(2), e.join(3)
	_, er := alice.Request("friend.keys", map[string]any{"to": tok(bob)})
	wantErr(t, er, "no_requests") // bob hasn't opened a request box
	h := sha256.Sum256([]byte("server-held"))
	mustT(t)(bob.Request("mailbox.open", map[string]any{"kind": "request", "token_hash": proto.B64(h[:])}))
	mustT(t)(bob.Request("dm.card.set", map[string]any{"card": map[string]any{"v": 1, "curve": "abc"}}))
	mustT(t)(bob.Request("mailbox.keys.put", map[string]any{"keys": []map[string]any{{"device": "d", "key_id": "1", "key": proto.B64("otk")}}}))
	var k struct {
		Keys []struct{ KeyID string `json:"key_id"` }
		Card struct{ Curve string }
	}
	json.Unmarshal(mustT(t)(alice.Request("friend.keys", map[string]any{"to": tok(bob)})), &k)
	if len(k.Keys) != 1 || k.Card.Curve != "abc" {
		t.Fatalf("keys %+v", k)
	}
	mustT(t)(alice.Request("friend.request", map[string]any{"to": tok(bob), "msg_id": "r1", "body": proto.B64("sealed request")}))
	if _, ok := bob.Next("mailbox.new", 2*time.Second); !ok {
		t.Fatal("bob got no request")
	}
}
