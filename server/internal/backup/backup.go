// Package backup makes and restores whole-server backups, also to move a server to another
// computer. One zip, the same layout the admin panel has always written:
//
//	decibel.db (consistent snapshot), decibel.toml, server.key (so the fingerprint stays the same and
//	members get no warning), files/, dmblobs/, apps/ and anything else in the data folder, README.txt.
//
// Host-specific certificates (tls.*), older backups, logs and the live database files are left out.
// Restoring never overwrites an existing server unless forced.
package backup

import (
	"archive/zip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func skip(rel string) bool {
	base := path.Base(rel)
	switch {
	case rel == "decibel.db", strings.HasPrefix(base, "decibel.db-"), base == "tls.crt", base == "tls.key":
		return true
	case rel == "backups" || strings.HasPrefix(rel, "backups/"):
		return true
	case rel == "decibel.toml", rel == "README.txt", strings.HasSuffix(base, ".log"):
		return true
	}
	return false
}

// Create writes the backup zip. db is the open live database (VACUUM INTO makes a consistent copy
// while the server keeps running). cfgPath may be empty.
func Create(db *sql.DB, cfgPath, dataDir string, w io.Writer) (files int, err error) {
	tmp, err := os.MkdirTemp("", "decibel-backup-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, "decibel.db")
	if _, err := db.Exec(`VACUUM INTO ?`, snap); err != nil {
		return 0, fmt.Errorf("copying the database: %w", err)
	}
	zw := zip.NewWriter(w)
	add := func(src, as string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		st, err := in.Stat()
		if err != nil {
			return err
		}
		h, _ := zip.FileInfoHeader(st)
		h.Name = as
		h.Method = zip.Deflate
		out, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		files++
		return err
	}
	if err := add(snap, "decibel.db"); err != nil {
		return files, err
	}
	if cfgPath != "" {
		if _, err := os.Stat(cfgPath); err == nil {
			if err := add(cfgPath, "decibel.toml"); err != nil {
				return files, err
			}
		}
	}
	err = filepath.WalkDir(dataDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		rel, _ := filepath.Rel(dataDir, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if skip(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		return add(p, rel)
	})
	if err != nil {
		return files, err
	}
	if wr, err := zw.Create("README.txt"); err == nil {
		io.WriteString(wr, "Decibel server backup, "+time.Now().Format(time.RFC1123)+"\n\n"+
			"Move or restore it: decibel restore <this file> --into <folder>, then start the server in that folder.\n"+
			"The server key is inside, so the fingerprint stays the same and members get no warning.\n"+
			"Keep this file private: it contains the server key and all messages.\n")
	}
	return files, zw.Close()
}

var dataDirLine = regexp.MustCompile(`(?m)^(\s*data_dir\s*=\s*)"[^"]*"`)

// Restore unpacks a backup zip into dir: decibel.toml there, everything else into dir/data.
// dir must not hold a server already unless force. decibel.toml's data_dir is set to ./data.
func Restore(zipPath, dir string, force bool) (files int, err error) {
	if _, err := os.Stat(filepath.Join(dir, "data", "server.key")); err == nil && !force {
		return 0, errors.New("that folder already has a server (data/server.key); pick an empty folder or use --force")
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, fmt.Errorf("not a Decibel backup: %w", err)
	}
	defer zr.Close()
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	if !have["decibel.db"] {
		return 0, errors.New("this file is not a Decibel backup (no decibel.db)")
	}
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if f.FileInfo().IsDir() || name == "README.txt" || strings.HasPrefix(name, "/") || name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") || strings.Contains(name, `\`) {
			continue // only plain files inside the folder
		}
		dst := filepath.Join(dir, "data", filepath.FromSlash(name))
		if name == "decibel.toml" {
			dst = filepath.Join(dir, "decibel.toml")
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return files, err
		}
		rc, err := f.Open()
		if err != nil {
			return files, err
		}
		b, err := io.ReadAll(io.LimitReader(rc, 8<<30))
		rc.Close()
		if err != nil {
			return files, err
		}
		if name == "decibel.toml" {
			b = dataDirLine.ReplaceAll(b, []byte(`${1}"./data"`))
		}
		if err := os.WriteFile(dst, b, 0o600); err != nil {
			return files, err
		}
		files++
	}
	return files, nil
}
