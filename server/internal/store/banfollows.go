package store

import (
	"crypto/ed25519"
	"encoding/json"
)

// Shared ban lists: bans a server chose to share (bans.shared), and other servers' lists it follows.

func (s *Store) SetBanShared(k ed25519.PublicKey, shared bool) error {
	v := 0
	if shared {
		v = 1
	}
	_, err := s.DB.Exec(`UPDATE bans SET shared=? WHERE key=?`, v, []byte(k))
	return err
}

// SharedBans: the bans this server publishes at /api/banlist.
func (s *Store) SharedBans() ([]Ban, error) {
	all, err := s.Bans()
	out := []Ban{}
	for _, b := range all {
		if b.Shared {
			out = append(out, b)
		}
	}
	return out, err
}

// BanEntry is one shared ban as another server published it.
type BanEntry struct {
	Token  string `json:"token"`
	Reason string `json:"reason"`
	At     int64  `json:"at"`
}

type BanFollow struct {
	ID        int64      `json:"id"`
	Address   string     `json:"address"`
	FP        string     `json:"fingerprint"`
	Name      string     `json:"name"`
	Mode      string     `json:"mode"` // notify | block
	Entries   []BanEntry `json:"entries"`
	FetchedAt int64      `json:"fetched_at"`
	Error     string     `json:"error"`
}

func (s *Store) AddBanFollow(address, fp, mode string) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO ban_follows(address, fp, mode, created_at) VALUES(?,?,?,?)`, address, fp, mode, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteBanFollow(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM ban_follows WHERE id=?`, id)
	return err
}

func (s *Store) SetBanFollowMode(id int64, mode string) error {
	_, err := s.DB.Exec(`UPDATE ban_follows SET mode=? WHERE id=?`, mode, id)
	return err
}

// UpdateBanFollow stores a fetch result: entries (on success) or the error (entries are dropped
// when the key changed, kept on a plain network error).
func (s *Store) UpdateBanFollow(id int64, name string, entries []BanEntry, errText string, dropEntries bool) error {
	if errText != "" {
		q := `UPDATE ban_follows SET error=?, fetched_at=? WHERE id=?`
		if dropEntries {
			q = `UPDATE ban_follows SET error=?, fetched_at=?, entries='[]' WHERE id=?`
		}
		_, err := s.DB.Exec(q, errText, now(), id)
		return err
	}
	b, _ := json.Marshal(entries)
	_, err := s.DB.Exec(`UPDATE ban_follows SET name=?, entries=?, error='', fetched_at=? WHERE id=?`, name, string(b), now(), id)
	return err
}

func (s *Store) BanFollows() ([]BanFollow, error) {
	rows, err := s.DB.Query(`SELECT id, address, fp, name, mode, entries, fetched_at, error FROM ban_follows ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BanFollow{}
	for rows.Next() {
		var f BanFollow
		var e string
		rows.Scan(&f.ID, &f.Address, &f.FP, &f.Name, &f.Mode, &e, &f.FetchedAt, &f.Error)
		json.Unmarshal([]byte(e), &f.Entries)
		if f.Entries == nil {
			f.Entries = []BanEntry{}
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// MarkBanSeen: moderators were told about token from this list once; false if they already were.
func (s *Store) MarkBanSeen(followID int64, token string) bool {
	res, err := s.DB.Exec(`INSERT OR IGNORE INTO ban_follow_seen(follow_id, token) VALUES(?,?)`, followID, token)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}
