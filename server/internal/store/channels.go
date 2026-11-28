package store

type Channel struct {
	ID          int64  `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Topic       string `json:"topic"`
	ParentID    *int64 `json:"parent_id"`
	Position    int    `json:"position"`
	SlowmodeSec int    `json:"slowmode_sec"`
	UserLimit   int    `json:"user_limit"`
	BitrateKbps int    `json:"bitrate_kbps"`
	// App: for kind "app", the id of the host-installed app the channel shows.
	App string `json:"app,omitempty"`
	// Stage: a voice channel where only speakers are heard; everyone else listens and can raise a hand.
	Stage bool `json:"stage,omitempty"`
}

type Override struct {
	ChannelID int64  `json:"channel_id"`
	RoleID    int64  `json:"role_id"`
	Allow     uint64 `json:"allow,string"`
	Deny      uint64 `json:"deny,string"`
}

func (s *Store) CreateChannel(c Channel) (int64, error) {
	r, err := s.DB.Exec(`INSERT INTO channels(kind, name, topic, parent_id, position, slowmode_sec, user_limit, bitrate_kbps, app, stage) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		c.Kind, c.Name, c.Topic, c.ParentID, c.Position, c.SlowmodeSec, c.UserLimit, c.BitrateKbps, c.App, c.Stage)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateChannel(c Channel) error {
	_, err := s.DB.Exec(`UPDATE channels SET name=?, topic=?, parent_id=?, position=?, slowmode_sec=?, user_limit=?, bitrate_kbps=?, app=?, stage=? WHERE id=?`,
		c.Name, c.Topic, c.ParentID, c.Position, c.SlowmodeSec, c.UserLimit, c.BitrateKbps, c.App, c.Stage, c.ID)
	return err
}

func (s *Store) DeleteChannel(id int64) error {
	if _, err := s.DB.Exec(`UPDATE channels SET parent_id=NULL WHERE parent_id=?`, id); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM channels WHERE id=?`, id)
	return err
}

func (s *Store) Channel(id int64) (*Channel, error) {
	var c Channel
	err := s.DB.QueryRow(`SELECT id, kind, name, topic, parent_id, position, slowmode_sec, user_limit, bitrate_kbps, app, stage FROM channels WHERE id=?`, id).
		Scan(&c.ID, &c.Kind, &c.Name, &c.Topic, &c.ParentID, &c.Position, &c.SlowmodeSec, &c.UserLimit, &c.BitrateKbps, &c.App, &c.Stage)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) Channels() ([]Channel, error) {
	rows, err := s.DB.Query(`SELECT id, kind, name, topic, parent_id, position, slowmode_sec, user_limit, bitrate_kbps, app, stage FROM channels ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Channel{}
	for rows.Next() {
		var c Channel
		rows.Scan(&c.ID, &c.Kind, &c.Name, &c.Topic, &c.ParentID, &c.Position, &c.SlowmodeSec, &c.UserLimit, &c.BitrateKbps, &c.App, &c.Stage)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Overrides(channelID int64) []Override {
	rows, err := s.DB.Query(`SELECT channel_id, role_id, allow, deny FROM channel_overrides WHERE channel_id=?`, channelID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []Override
	for rows.Next() {
		var o Override
		var a, d int64
		rows.Scan(&o.ChannelID, &o.RoleID, &a, &d)
		o.Allow, o.Deny = uint64(a), uint64(d)
		out = append(out, o)
	}
	return out
}

func (s *Store) AllOverrides() []Override {
	rows, err := s.DB.Query(`SELECT channel_id, role_id, allow, deny FROM channel_overrides`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []Override{}
	for rows.Next() {
		var o Override
		var a, d int64
		rows.Scan(&o.ChannelID, &o.RoleID, &a, &d)
		o.Allow, o.Deny = uint64(a), uint64(d)
		out = append(out, o)
	}
	return out
}

func (s *Store) SetOverride(o Override) error {
	if o.Allow == 0 && o.Deny == 0 {
		_, err := s.DB.Exec(`DELETE FROM channel_overrides WHERE channel_id=? AND role_id=?`, o.ChannelID, o.RoleID)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO channel_overrides(channel_id, role_id, allow, deny) VALUES(?,?,?,?)
		ON CONFLICT(channel_id, role_id) DO UPDATE SET allow=excluded.allow, deny=excluded.deny`, o.ChannelID, o.RoleID, int64(o.Allow), int64(o.Deny))
	return err
}
