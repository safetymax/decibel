package backup

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"decibel/internal/store"
)

func TestBackupRestore(t *testing.T) {
	src := t.TempDir()
	data := filepath.Join(src, "data")
	os.MkdirAll(filepath.Join(data, "files", "ab"), 0o700)
	os.MkdirAll(filepath.Join(data, "backups"), 0o700)
	os.WriteFile(filepath.Join(data, "server.key"), []byte("KEY"), 0o600)
	os.WriteFile(filepath.Join(data, "tls.key"), []byte("host-specific"), 0o600)
	os.WriteFile(filepath.Join(data, "files", "ab", "abcd"), []byte("file"), 0o600)
	os.WriteFile(filepath.Join(data, "backups", "old.zip"), []byte("x"), 0o600)
	cfg := filepath.Join(src, "decibel.toml")
	os.WriteFile(cfg, []byte("[server]\nname = \"Friday Club\"\ndata_dir = \"/srv/old/data\"\n"), 0o600)
	st, err := store.Open(filepath.Join(data, "decibel.db"))
	if err != nil {
		t.Fatal(err)
	}
	st.SetMeta("hello", "world")
	var buf bytes.Buffer
	if _, err := Create(st.DB, cfg, data, &buf); err != nil {
		t.Fatal(err)
	}
	st.DB.Close()
	// nothing host-specific or nested backups inside
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	for _, f := range zr.File {
		if strings.Contains(f.Name, "tls.") || strings.Contains(f.Name, "backups/") || strings.HasSuffix(f.Name, "-wal") {
			t.Fatalf("should not be in a backup: %s", f.Name)
		}
	}
	zipPath := filepath.Join(t.TempDir(), "b.zip")
	os.WriteFile(zipPath, buf.Bytes(), 0o600)
	dst := t.TempDir()
	if _, err := Restore(zipPath, dst, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "data", "server.key")); string(b) != "KEY" {
		t.Fatal("server key not restored")
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "decibel.toml")); !strings.Contains(string(b), `data_dir = "./data"`) || !strings.Contains(string(b), "Friday Club") {
		t.Fatalf("config: %s", b)
	}
	st2, err := store.Open(filepath.Join(dst, "data", "decibel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.DB.Close()
	if st2.Meta("hello") != "world" {
		t.Fatal("database not restored")
	}
	// never over an existing server
	if _, err := Restore(zipPath, dst, false); err == nil {
		t.Fatal("restored over an existing server")
	}
	junk := filepath.Join(t.TempDir(), "junk.zip")
	os.WriteFile(junk, []byte("junk"), 0o600)
	if _, err := Restore(junk, t.TempDir(), false); err == nil {
		t.Fatal("junk accepted")
	}
}
