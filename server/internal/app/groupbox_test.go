package app

import (
	"crypto/sha256"
	"testing"

	"decibel/internal/proto"
)

// Group DMs (M3b): members open a "group" mailbox whose token they share with the group.
func TestGroupMailboxKind(t *testing.T) {
	e := newEnv(t)
	e.app.C().DM.Mailboxes = true
	h := sha256.Sum256([]byte("group token"))
	mustT(t)(e.owner.Request("mailbox.open", map[string]any{"kind": "group", "token_hash": proto.B64(h[:])}))
	_, er := e.owner.Request("mailbox.open", map[string]any{"kind": "party", "token_hash": proto.B64(h[:])})
	wantErr(t, er, "bad_request")
}
