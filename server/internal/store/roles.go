package store

import "crypto/ed25519"

type Role struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Position int    `json:"position"`
	Perms    uint64 `json:"perms,string"`
}

func (s *Store) CreateRole(name, color string, position int) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO roles(name, color, position, perms) VALUES(?,?,?,0)`, name, color, position)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateRole(r Role) error {
	_, err := s.DB.Exec(`UPDATE roles SET name=?, color=?, position=?, perms=? WHERE id=?`, r.Name, r.Color, r.Position, int64(r.Perms), r.ID)
	return err
}

func (s *Store) DeleteRole(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM roles WHERE id=? AND id<>0`, id)
	return err
}

func (s *Store) Roles() ([]Role, error) {
	rows, err := s.DB.Query(`SELECT id, name, color, position, perms FROM roles ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Role
	for rows.Next() {
		var r Role
		var p int64
		rows.Scan(&r.ID, &r.Name, &r.Color, &r.Position, &p)
		r.Perms = uint64(p)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) AssignRole(k ed25519.PublicKey, roleID int64, on bool) error {
	if on {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO member_roles(key, role_id) VALUES(?,?)`, []byte(k), roleID)
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM member_roles WHERE key=? AND role_id=?`, []byte(k), roleID)
	return err
}

func (s *Store) MemberRoles(k []byte) []int64 {
	rows, err := s.DB.Query(`SELECT role_id FROM member_roles WHERE key=? ORDER BY role_id`, k)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}
