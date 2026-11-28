package app

import (
	"encoding/json"
	"testing"
	"time"

	"decibel/internal/ident"
	"decibel/internal/store"
)

func TestImportedWritersAssign(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	lea := store.ImportKey("discord:9")
	for i := 0; i < 3; i++ {
		if _, err := e.app.Store.ImportMessage(ch, lea, "lea", "discord", "old", nil, int64(1000+i), nil); err != nil {
			t.Fatal(err)
		}
	}
	m := e.join(7)
	leaTok, memTok := ident.AccountToken(lea), ident.AccountToken(m.Pub())
	// Members without Manage server can't see or move them.
	if _, er := m.Request("imported.writers", map[string]any{}); er == nil {
		t.Fatal("member listed writers")
	}
	var w struct{ Writers []importedWriter }
	json.Unmarshal(mustT(t)(e.owner.Request("imported.writers", map[string]any{})), &w)
	if len(w.Writers) != 1 || w.Writers[0].Name != "lea" || w.Writers[0].Count != 3 || w.Writers[0].Writer != leaTok {
		t.Fatalf("writers %+v", w)
	}
	if _, er := e.owner.Request("imported.assign", map[string]any{"writer": leaTok, "member": ident.AccountToken(store.ImportKey("nobody"))}); er == nil {
		t.Fatal("assigned to a non-member")
	}
	mustT(t)(e.owner.Request("imported.assign", map[string]any{"writer": leaTok, "member": memTok}))
	if _, ok := m.Next("imported.moved", 2*time.Second); !ok {
		t.Fatal("no imported.moved push")
	}
	ms, _ := e.app.Store.History(ch, 1<<62, 50)
	n := 0
	for _, x := range ms {
		if x.Origin == "discord" {
			if x.Author != memTok || x.Webhook != "lea" {
				t.Fatalf("not moved %+v", x)
			}
			n++
		}
	}
	if n != 3 {
		t.Fatalf("moved %d", n)
	}
	json.Unmarshal(mustT(t)(e.owner.Request("imported.writers", map[string]any{})), &w)
	if w.Writers[0].Member != memTok || w.Writers[0].Writer != leaTok {
		t.Fatalf("after assign %+v", w.Writers)
	}
	// Undo puts them back under the stand-in.
	mustT(t)(e.owner.Request("imported.unassign", map[string]any{"member": memTok, "name": "lea"}))
	ms, _ = e.app.Store.History(ch, 1<<62, 50)
	for _, x := range ms {
		if x.Origin == "discord" && x.Author != leaTok {
			t.Fatalf("undo %+v", x)
		}
	}
}
