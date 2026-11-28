package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// Migration 3 rebuilds the channels table; messages must survive it.
func TestMigration3KeepsMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range migrations()[:2] {
		if _, err := db.Exec(m); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
	}
	db.Exec("PRAGMA user_version=2")
	db.Exec(`INSERT INTO channels(id, kind, name) VALUES(7, 'text', 'general')`)
	db.Exec(`INSERT INTO messages(channel_id, author_key, body, created_at) VALUES(7, x'01', 'hi', 1)`)
	db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM messages WHERE channel_id=7`).Scan(&n)
	if n != 1 {
		t.Fatalf("messages lost: %d", n)
	}
	if _, err := s.CreateChannel(Channel{Kind: "voice", Name: "Lounge", UserLimit: 5}); err != nil {
		t.Fatal(err)
	}
	var perms uint64
	s.DB.QueryRow(`SELECT perms FROM roles WHERE id=0`).Scan(&perms)
	if perms&(1<<12) == 0 || perms&(1<<13) == 0 {
		t.Fatalf("@everyone lacks CONNECT/SPEAK: %b", perms)
	}
	var fk int
	s.DB.QueryRow(`PRAGMA foreign_keys`).Scan(&fk)
	if fk != 1 {
		t.Fatal("foreign keys left off")
	}
}
