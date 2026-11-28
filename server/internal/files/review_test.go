package files

import (
	"strings"
	"testing"
	"time"
)

func TestGCRemovesOnlyUnreferencedOldFiles(t *testing.T) {
	f := newFiles(t, 1<<20)
	keep, _ := f.Put(me, strings.NewReader("kept"), 100)
	drop, _ := f.Put(me, strings.NewReader("dropped"), 100)
	fresh, _ := f.Put(me, strings.NewReader("fresh"), 100)
	f.Store.DB.Exec(`UPDATE files SET created_at=0 WHERE hash IN (?,?)`, keep.Hash, drop.Hash)
	f.Store.CreateEmoji("k", keep.Hash, me)
	n, err := f.GC(time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("gc removed %d (%v)", n, err)
	}
	if f.Store.File(drop.Hash) != nil || f.Store.File(keep.Hash) == nil || f.Store.File(fresh.Hash) == nil {
		t.Fatal("wrong files collected")
	}
}

func TestPerUserUploadBudget(t *testing.T) {
	f := newFiles(t, 1<<20)
	f.UserBudget = func() int64 { return 10 }
	if _, err := f.Put(me, strings.NewReader("123456"), 100); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Put(me, strings.NewReader("7890ab"), 100); code(err) != "upload_budget" {
		t.Fatalf("got %v", err)
	}
}
