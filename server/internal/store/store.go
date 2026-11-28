// Package store owns the SQLite database. Query helpers live next to the
// features that need them (one file per feature in this package).
package store

import (
	"database/sql"
	_ "embed"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

type Store struct{ DB *sql.DB }

// migrations are split on "-- migration N" markers in schema.sql.
func migrations() []string {
	var out []string
	for _, part := range strings.Split(schema, "-- migration ")[1:] {
		out = append(out, part[strings.Index(part, "\n")+1:])
	}
	return out
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // serialize writes; SQLite + one server process
	s := &Store{DB: db}
	// Some migrations rebuild tables; foreign keys must be off meanwhile so nothing cascades.
	if _, err := db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return nil, err
	}
	for i, m := range migrations() {
		if s.SchemaVersion() > i {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(m); err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", i+1)); err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) SchemaVersion() int {
	var v int
	s.DB.QueryRow("PRAGMA user_version").Scan(&v)
	return v
}

func (s *Store) Close() error { return s.DB.Close() }

// Meta get/set for small server state (setup code, raid lock).
func (s *Store) Meta(k string) string {
	var v string
	s.DB.QueryRow(`SELECT v FROM meta WHERE k=?`, k).Scan(&v)
	return v
}

func (s *Store) SetMeta(k, v string) error {
	if v == "" {
		_, err := s.DB.Exec(`DELETE FROM meta WHERE k=?`, k)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO meta(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
	return err
}
