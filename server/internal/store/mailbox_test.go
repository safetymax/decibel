package store

import (
	"path/filepath"
	"testing"
)

func TestMailboxes(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bob := []byte("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	s.AddMember(bob, false)
	id, err := s.OpenMailbox(bob, "friend", TokenHash([]byte("tok")), 0, -1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckToken(id, []byte("nope")); err != ErrBadToken {
		t.Fatalf("bad token: %v", err)
	}
	owner, err := s.CheckToken(id, []byte("tok"))
	if err != nil || string(owner) != string(bob) {
		t.Fatal("good token refused")
	}
	if _, err := s.Deposit(id, "m1", make([]byte, 600), bob, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Deposit(id, "m1", []byte("x"), bob, 1000); err != ErrDuplicate {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := s.Deposit(id, "m2", make([]byte, 600), bob, 1000); err != ErrMailboxFull {
		t.Fatalf("quota: %v", err)
	}
	es, _ := s.Fetch(bob, 0, 10)
	if len(es) != 1 || es[0].MsgID != "m1" {
		t.Fatalf("fetch %+v", es)
	}
	s.Ack(bob, []int64{es[0].ID})
	if es, _ := s.Fetch(bob, 0, 10); len(es) != 0 {
		t.Fatal("ack did not delete")
	}
	// One-use request mailbox.
	rid, _ := s.OpenMailbox(bob, "request", TokenHash([]byte("r")), 0, 1)
	s.Deposit(rid, "q1", []byte("hi"), bob, 1000)
	if _, err := s.CheckToken(rid, []byte("r")); err != ErrNoMailbox {
		t.Fatal("used-up request mailbox still open")
	}
	// Pre-keys: one-time keys are handed out once, then the fallback.
	s.PutPreKeys(bob, []PreKey{{Device: "d1", KeyID: "1", Key: []byte("k1")}, {Device: "d1", KeyID: "f", Key: []byte("fb"), Fallback: true}})
	k, _ := s.TakePreKeys(bob)
	if len(k) != 1 || string(k[0].Key) != "k1" {
		t.Fatalf("first take %+v", k)
	}
	k, _ = s.TakePreKeys(bob)
	if len(k) != 1 || !k[0].Fallback {
		t.Fatalf("second take should be the fallback: %+v", k)
	}
	if err := s.CloseMailbox(bob, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckToken(id, []byte("tok")); err != ErrNoMailbox {
		t.Fatal("closed mailbox still accepts")
	}
}

func TestPerDeviceAcks(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	al := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	s.AddMember(al, false)
	id, _ := s.OpenMailbox(al, "friend", TokenHash([]byte("t")), 0, -1)
	s.SeenDevice(al, "laptop")
	s.SeenDevice(al, "pc")
	s.Deposit(id, "m1", []byte("hello"), al, 1<<20)
	s.Deposit(id, "m2", []byte("again"), al, 1<<20)
	es, _ := s.FetchFor(al, "laptop", 0, 10)
	if len(es) != 2 {
		t.Fatalf("laptop sees %d", len(es))
	}
	s.AckFor(al, "laptop", []int64{es[0].ID})
	if n, _ := s.FetchFor(al, "laptop", 0, 10); len(n) != 1 {
		t.Fatalf("laptop after ack sees %d", len(n))
	}
	if n, _ := s.FetchFor(al, "pc", 0, 10); len(n) != 2 {
		t.Fatalf("pc must still see both, sees %d", len(n))
	}
	s.AckFor(al, "pc", []int64{es[0].ID})
	if all, _ := s.Fetch(al, 0, 10); len(all) != 1 || all[0].MsgID != "m2" {
		t.Fatalf("m1 must be gone once both acked: %+v", all)
	}
	// A device that hasn't fetched for over 30 days doesn't hold mail back.
	s.DB.Exec(`UPDATE mailbox_devices SET last_seen=0 WHERE device='pc'`)
	s.AckFor(al, "laptop", []int64{es[1].ID})
	if all, _ := s.Fetch(al, 0, 10); len(all) != 0 {
		t.Fatalf("stale device held mail: %+v", all)
	}
	// Forgetting a device releases what only it hadn't acked, and drops its pre-keys.
	s.SeenDevice(al, "pc")
	s.Deposit(id, "m3", []byte("x"), al, 1<<20)
	e3, _ := s.FetchFor(al, "laptop", 0, 10)
	s.AckFor(al, "laptop", []int64{e3[0].ID})
	s.PutPreKeys(al, []PreKey{{Device: "pc", KeyID: "k1", Key: []byte("k")}})
	s.ForgetDevice(al, "pc")
	if all, _ := s.Fetch(al, 0, 10); len(all) != 0 {
		t.Fatalf("forgotten device held mail: %+v", all)
	}
	if s.CountPreKeys(al, "pc") != 0 {
		t.Fatal("forgotten device kept pre-keys")
	}
}
