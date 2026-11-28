package store

import (
	"crypto/rand"
	"encoding/base64"
)

// Encrypted DM attachments: opaque blobs deposited into a member's mailbox. The bytes live on disk
// (the app keeps them in data/dmblobs/<id>); this table is the bookkeeping for quota, owner and expiry.

// AddBlob records a blob of size bytes for mailbox id; it refuses when the owner would go over quota.
func (s *Store) AddBlob(mailboxID string, owner []byte, size int64, quota int64) (string, error) {
	if s.OwnerStored(owner)+size > quota {
		return "", ErrMailboxFull
	}
	b := make([]byte, 18)
	rand.Read(b)
	id := base64.RawURLEncoding.EncodeToString(b)
	_, err := s.DB.Exec(`INSERT INTO dm_blobs(id, mailbox_id, size, created_at) VALUES(?,?,?,?)`, id, mailboxID, size, now())
	return id, err
}

// BlobOwned reports whether blob id sits in one of owner's mailboxes.
func (s *Store) BlobOwned(owner []byte, id string) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM dm_blobs b JOIN mailboxes m ON m.id=b.mailbox_id WHERE b.id=? AND m.owner_key=?`, id, owner).Scan(&n)
	return n > 0
}

// DeleteBlobs removes owner's blobs by id and returns the ids that were removed.
func (s *Store) DeleteBlobs(owner []byte, ids []string) []string {
	out := []string{}
	for _, id := range ids {
		r, err := s.DB.Exec(`DELETE FROM dm_blobs WHERE id=? AND mailbox_id IN (SELECT id FROM mailboxes WHERE owner_key=?)`, id, owner)
		if err == nil {
			if n, _ := r.RowsAffected(); n > 0 {
				out = append(out, id)
			}
		}
	}
	return out
}

// PruneBlobs removes blobs older than cutoff (and returns their ids so the files can go too).
func (s *Store) PruneBlobs(cutoffMs int64) []string {
	rows, err := s.DB.Query(`SELECT id FROM dm_blobs WHERE created_at < ?`, cutoffMs)
	if err != nil {
		return nil
	}
	ids := []string{}
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		s.DB.Exec(`DELETE FROM dm_blobs WHERE id=?`, id)
	}
	return ids
}

// BlobIDs lists every blob id still recorded (to sweep orphaned files, e.g. after a mailbox was closed).
func (s *Store) BlobIDs() map[string]bool {
	out := map[string]bool{}
	rows, err := s.DB.Query(`SELECT id FROM dm_blobs`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		rows.Scan(&id)
		out[id] = true
	}
	return out
}
