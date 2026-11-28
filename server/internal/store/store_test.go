package store

import (
	"path/filepath"
	"testing"
)

func TestMigrationsApplyAndAreIdempotent(t *testing.T) {
	p := filepath.Join(t.TempDir(), "decibel.db")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	v1 := s.SchemaVersion()
	if v1 < 1 {
		t.Fatalf("schema version %d", v1)
	}
	for _, tbl := range []string{"members", "roles", "member_roles", "channels", "channel_overrides", "messages",
		"attachments", "reactions", "files", "invites", "bans", "audit", "emoji", "meta"} {
		var n int
		if err := s.DB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&n); err != nil || n != 1 {
			t.Errorf("table %s missing", tbl)
		}
	}
	s.Close()
	s2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if s2.SchemaVersion() != v1 {
		t.Fatal("version changed on reopen")
	}
	var everyone int
	s2.DB.QueryRow(`SELECT count(*) FROM roles WHERE id=0`).Scan(&everyone)
	if everyone != 1 {
		t.Fatal("@everyone role not seeded")
	}
}
