package store

import "crypto/ed25519"

type File struct {
	Hash     string `json:"hash"`
	Size     int64  `json:"size"`
	Mime     string `json:"mime"`
	Uploader []byte `json:"-"`
}

func (s *Store) InsertFile(f File, by ed25519.PublicKey) error {
	_, err := s.DB.Exec(`INSERT INTO files(hash, size, mime, uploader_key, created_at) VALUES(?,?,?,?,?) ON CONFLICT(hash) DO NOTHING`,
		f.Hash, f.Size, f.Mime, []byte(by), now())
	return err
}

func (s *Store) File(hash string) *File {
	var f File
	if err := s.DB.QueryRow(`SELECT hash, size, mime, uploader_key FROM files WHERE hash=?`, hash).Scan(&f.Hash, &f.Size, &f.Mime, &f.Uploader); err != nil {
		return nil
	}
	return &f
}

func (s *Store) FilesTotal() int64 {
	var n int64
	s.DB.QueryRow(`SELECT coalesce(sum(size),0) FROM files`).Scan(&n)
	return n
}

// NoteUpload records that key uploaded hash (every upload, including duplicates).
func (s *Store) NoteUpload(hash string, size int64, k ed25519.PublicKey) error {
	_, err := s.DB.Exec(`INSERT INTO file_uploaders(hash, key, at, size) VALUES(?,?,?,?)`, hash, []byte(k), now(), size)
	return err
}

// IsUploader reports whether key has uploaded hash at some point.
func (s *Store) IsUploader(hash string, k ed25519.PublicKey) bool {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM file_uploaders WHERE hash=? AND key=?`, hash, []byte(k)).Scan(&n)
	return n > 0
}

// UploadedSince is the number of bytes key uploaded after sinceMs.
func (s *Store) UploadedSince(k ed25519.PublicKey, sinceMs int64) int64 {
	var n int64
	s.DB.QueryRow(`SELECT coalesce(sum(size),0) FROM file_uploaders WHERE key=? AND at>?`, []byte(k), sinceMs).Scan(&n)
	return n
}

// UnreferencedFiles lists files older than beforeMs that no message, emoji or profile uses.
func (s *Store) UnreferencedFiles(beforeMs int64) ([]string, error) {
	rows, err := s.DB.Query(`SELECT f.hash FROM files f WHERE f.created_at < ?
		AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.hash=f.hash)
		AND NOT EXISTS (SELECT 1 FROM emoji e WHERE e.hash=f.hash)
		AND NOT EXISTS (SELECT 1 FROM sounds so WHERE so.hash=f.hash)
		AND NOT EXISTS (SELECT 1 FROM members m WHERE instr(coalesce(m.profile_json,''), f.hash) > 0)`, beforeMs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		rows.Scan(&h)
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) DeleteFile(hash string) error {
	if _, err := s.DB.Exec(`DELETE FROM file_uploaders WHERE hash=?`, hash); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM files WHERE hash=?`, hash)
	return err
}
