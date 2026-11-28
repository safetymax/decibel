package app

import (
	"context"
	"encoding/base64"
	"os"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"decibel/internal/config"
	"decibel/internal/directory"
	"decibel/internal/hub"
	"decibel/internal/perm"
	"decibel/internal/proto"
	"decibel/internal/reach"
	"decibel/internal/store"
)

func (a *App) registerAdmin() {
	h := a.Hub
	h.Register("invite.create", a.inviteCreate)
	h.Register("invite.list", a.inviteList)
	h.Register("invite.delete", a.inviteDelete)
	h.Register("channel.create", a.channelCreate)
	h.Register("channel.update", a.channelUpdate)
	h.Register("channel.delete", a.channelDelete)
	h.Register("channel.reorder", a.channelReorder)
	h.Register("override.set", a.overrideSet)
	h.Register("role.create", a.roleCreate)
	h.Register("role.update", a.roleUpdate)
	h.Register("role.delete", a.roleDelete)
	h.Register("role.assign", a.roleAssign)
	h.Register("emoji.create", a.emojiCreate)
	h.Register("emoji.delete", a.emojiDelete)
	h.Register("server.config.get", a.configGet)
	h.Register("server.config.set", a.configSet)
	h.Register("server.reach", a.reachCheck)
}

// Reach runs the "can friends reach this server?" self-test (see package reach).
func (a *App) Reach(ctx context.Context) reach.Report {
	c := a.C()
	in := reach.Inputs{Tailscale: c.TLS.Mode == "tailscale", MappingEnabled: a.PortMap != nil, PublicHost: c.Server.PublicHost, FP: a.FP, Dial: reach.TLSDial,
		CACert: c.TLS.Source(a.Dev) == "files"}
	if a.PortMap != nil {
		in.Status = a.PortMap.Status()
	}
	in.MappingSetting = c.Network.PortMapping
	if h, p, err := net.SplitHostPort(c.Server.Listen); err == nil {
		in.Port, _ = strconv.Atoi(p)
		ip := net.ParseIP(h)
		in.LocalOnly = h == "localhost" || (ip != nil && ip.IsLoopback())
	}
	return reach.Check(ctx, in)
}

func (a *App) reachCheck(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	return a.Reach(context.Background()), nil
}

// InviteLinkNoCode: this server's address + fingerprint without an invite (to follow its shared ban list).
func (a *App) InviteLinkNoCode() string { return strings.TrimSuffix(a.InviteLink(""), "&i=") }

// InviteLink formats the shareable decibel:// link.
func (a *App) InviteLink(code string) string {
	host := a.C().Server.PublicHost
	port := "7700"
	if i := strings.LastIndex(a.C().Server.Listen, ":"); i >= 0 {
		port = a.C().Server.Listen[i+1:]
	}
	// The address the router opened for us, but only for a self-signed server: a CA certificate is
	// for a hostname, so an invite to a raw IP would fail its check.
	if host == "" && a.PortMap != nil && a.C().TLS.Source(a.Dev) == "self" {
		st := a.PortMap.Status()
		if ip := net.ParseIP(st.ExternalIP); ip != nil && !reach.NotPublic(ip) {
			host = ip.String()
			if st.ExternalPort != 0 {
				port = strconv.Itoa(st.ExternalPort)
			}
		}
	}
	if host == "" {
		if i := strings.LastIndex(a.C().Server.Listen, ":"); i >= 0 {
			host = a.C().Server.Listen[:i]
		}
	}
	return fmt.Sprintf("decibel://%s:%s/?fp=%s&i=%s", host, port, a.FP, code)
}

func (a *App) inviteCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		MaxUses      int    `json:"max_uses"`
		ExpiresInSec int64  `json:"expires_in_sec"`
		RoleID       *int64 `json:"role_id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	if req.RoleID != nil {
		r := a.findRole(*req.RoleID)
		if r == nil || r.ID == 0 || a.need(s.Key(), 0, perm.MANAGE_ROLES) != nil || !a.canManageRole(s, r.Position) || r.Perms&^a.Perms(s.Key(), 0) != 0 {
			return nil, proto.Err("forbidden", "you can only attach roles below your own whose permissions you hold")
		}
	}
	var exp int64
	if req.ExpiresInSec > 0 {
		exp = time.Now().Add(time.Duration(req.ExpiresInSec) * time.Second).UnixMilli()
	}
	code, err := a.Guard.CreateInvite(s.Key(), req.MaxUses, exp, req.RoleID)
	if err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "invite.create", code, fmt.Sprintf("max_uses=%d", req.MaxUses))
	return map[string]any{"code": code, "link": a.InviteLink(code)}, nil
}

func (a *App) inviteList(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	inv, err := a.Store.Invites()
	out := []map[string]any{}
	for _, i := range inv {
		out = append(out, map[string]any{"code": i.Code, "uses": i.Uses, "max_uses": i.MaxUses, "expires_at": i.ExpiresAt, "role_id": i.RoleID, "link": a.InviteLink(i.Code)})
	}
	return map[string]any{"invites": out}, err
}

func (a *App) inviteDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Code string `json:"code"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "invite.delete", req.Code, "")
	return nil, a.Store.DeleteInvite(req.Code)
}

func checkName(n string, max int) error {
	if strings.TrimSpace(n) == "" || utf8.RuneCountInString(n) > max {
		return proto.Err("bad_name", fmt.Sprintf("name must be 1..%d characters", max))
	}
	return nil
}

// checkParent: a channel's parent must be a category (categories have no parent).
func (a *App) checkParent(c store.Channel) error {
	if c.ParentID == nil {
		return nil
	}
	if c.Kind == "category" {
		return proto.Err("bad_request", "categories can't be inside categories")
	}
	p, err := a.Store.Channel(*c.ParentID)
	if err != nil || p.Kind != "category" {
		return proto.Err("bad_request", "that category doesn't exist")
	}
	return nil
}

// channelReorder moves several channels at once (drag and drop in the sidebar): one refresh for all.
func (a *App) channelReorder(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Items []struct {
			ID       int64  `json:"id"`
			ParentID *int64 `json:"parent_id"`
			Position int    `json:"position"`
		} `json:"items"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	if len(req.Items) > 500 {
		return nil, proto.Err("bad_request", "too many channels")
	}
	for _, it := range req.Items {
		c, err := a.Store.Channel(it.ID)
		if err != nil {
			return nil, proto.Err("not_found", "no such channel")
		}
		c.ParentID, c.Position = it.ParentID, it.Position
		if err := a.checkParent(*c); err != nil {
			return nil, err
		}
		if err := a.Store.UpdateChannel(*c); err != nil {
			return nil, err
		}
	}
	a.Store.Audit(s.Key(), "channel.reorder", "", "")
	a.pushStructure()
	return nil, nil
}

func checkVoiceLimits(c store.Channel) error {
	if c.UserLimit < 0 || c.UserLimit > 99 {
		return proto.Err("bad_request", "user limit must be 0..99 (0 = no limit)")
	}
	if c.BitrateKbps != 0 && (c.BitrateKbps < 8 || c.BitrateKbps > 510) {
		return proto.Err("bad_request", "bitrate must be 8..510 kbps (0 = server default)")
	}
	return nil
}

func (a *App) channelCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var c store.Channel
	if err := parse(d, &c); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	// forum: every top-level message is a post (first line = title) with its replies as a thread.
	// wiki: editable pages (app/wiki.go) instead of messages.
	if c.Kind != "text" && c.Kind != "category" && c.Kind != "voice" && c.Kind != "app" && c.Kind != "forum" && c.Kind != "wiki" {
		return nil, proto.Err("bad_request", "kind must be text, voice, forum, wiki, app or category")
	}
	if c.Kind == "app" && (a.Apps.Get(c.App) == nil || !a.Apps.Get(c.App).In("channel")) {
		return nil, proto.Err("bad_request", "that app isn't installed on this server")
	}
	if c.Kind != "app" {
		c.App = ""
	}
	if c.Kind != "voice" {
		c.Stage = false
	}
	if err := checkVoiceLimits(c); err != nil {
		return nil, err
	}
	if err := a.checkParent(c); err != nil {
		return nil, err
	}
	if err := checkName(c.Name, 64); err != nil {
		return nil, err
	}
	id, err := a.Store.CreateChannel(c)
	if err != nil {
		return nil, err
	}
	ch, _ := a.Store.Channel(id)
	a.Store.Audit(s.Key(), "channel.create", c.Name, "")
	a.pushStructure()
	return map[string]any{"channel": ch}, nil
}

func (a *App) channelUpdate(s *hub.Session, d json.RawMessage) (any, error) {
	var patch map[string]json.RawMessage
	if err := parse(d, &patch); err != nil {
		return nil, err
	}
	var id int64
	json.Unmarshal(patch["id"], &id)
	ch, err := a.Store.Channel(id)
	if err != nil {
		return nil, proto.Err("not_found", "no such channel")
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(ch)
	merged := map[string]json.RawMessage{}
	json.Unmarshal(b, &merged)
	for k, v := range patch {
		if k != "id" && k != "kind" {
			merged[k] = v
		}
	}
	b, _ = json.Marshal(merged)
	var upd store.Channel
	if err := json.Unmarshal(b, &upd); err != nil {
		return nil, proto.Err("bad_request", err.Error())
	}
	if err := checkName(upd.Name, 64); err != nil {
		return nil, err
	}
	if upd.SlowmodeSec < 0 || upd.SlowmodeSec > 21600 {
		return nil, proto.Err("bad_request", "slowmode must be 0..21600 seconds")
	}
	if err := checkVoiceLimits(upd); err != nil {
		return nil, err
	}
	if err := a.checkParent(upd); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(upd.Topic) > 1024 {
		return nil, proto.Err("bad_request", "topic too long")
	}
	if ch.Kind != "app" {
		upd.App = ""
	} else if a.Apps.Get(upd.App) == nil || !a.Apps.Get(upd.App).In("channel") {
		return nil, proto.Err("bad_request", "that app isn't installed on this server")
	}
	if ch.Kind != "voice" {
		upd.Stage = false
	}
	if err := a.Store.UpdateChannel(upd); err != nil {
		return nil, err
	}
	if upd.Stage != ch.Stage {
		a.applyStage(upd)
	}
	a.Store.Audit(s.Key(), "channel.update", upd.Name, "")
	a.pushStructure()
	return map[string]any{"channel": upd}, nil
}

func (a *App) channelDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS); err != nil {
		return nil, err
	}
	ch, err := a.Store.Channel(req.ID)
	if err != nil {
		return nil, proto.Err("not_found", "no such channel")
	}
	if err := a.Store.DeleteChannel(req.ID); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "channel.delete", ch.Name, "")
	a.pushStructure()
	return nil, nil
}

func (a *App) overrideSet(s *hub.Session, d json.RawMessage) (any, error) {
	var o store.Override
	if err := parse(d, &o); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_CHANNELS|perm.MANAGE_ROLES); err != nil {
		return nil, err
	}
	if err := a.Store.SetOverride(o); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "override.set", strconv.FormatInt(o.ChannelID, 10), fmt.Sprintf("role %d allow %d deny %d", o.RoleID, o.Allow, o.Deny))
	a.pushStructure()
	return nil, nil
}

// canManageRole: owner, or role strictly below the actor's top role.
func (a *App) canManageRole(s *hub.Session, position int) bool {
	owner, roles := a.roleSet(s.Key())
	return owner || perm.Highest(roles) > position
}

// adminAtLevel: the actor holds a role with Administrator at or above position. Admins may
// grant roles at their own level (e.g. make someone else an Admin), but not take them away.
func (a *App) adminAtLevel(s *hub.Session, position int) bool {
	_, roles := a.roleSet(s.Key())
	for _, r := range roles {
		if r.Perms&perm.ADMIN != 0 && r.Position >= position {
			return true
		}
	}
	return false
}

func (a *App) roleCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var r store.Role
	if err := parse(d, &r); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_ROLES); err != nil {
		return nil, err
	}
	if err := checkName(r.Name, 32); err != nil {
		return nil, err
	}
	if !a.canManageRole(s, r.Position) || r.Position < 1 {
		return nil, proto.Err("forbidden", "role must be below your highest role")
	}
	// Non-owners can't grant permissions they don't hold.
	if r.Perms&^a.Perms(s.Key(), 0) != 0 {
		return nil, proto.Err("forbidden", "you can't grant permissions you don't have")
	}
	id, err := a.Store.CreateRole(r.Name, r.Color, r.Position)
	if err != nil {
		return nil, err
	}
	r.ID = id
	if err := a.Store.UpdateRole(r); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "role.create", r.Name, "")
	a.pushStructure()
	return map[string]any{"role": r}, nil
}

func (a *App) findRole(id int64) *store.Role {
	roles, _ := a.Store.Roles()
	for _, r := range roles {
		if r.ID == id {
			return &r
		}
	}
	return nil
}

func (a *App) roleUpdate(s *hub.Session, d json.RawMessage) (any, error) {
	var r store.Role
	if err := parse(d, &r); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_ROLES); err != nil {
		return nil, err
	}
	old := a.findRole(r.ID)
	if old == nil {
		return nil, proto.Err("not_found", "no such role")
	}
	if r.ID == 0 {
		r.Name, r.Position = old.Name, 0
	}
	if (r.ID != 0 && (!a.canManageRole(s, old.Position) || !a.canManageRole(s, r.Position))) || r.Perms&^a.Perms(s.Key(), 0) != 0 {
		return nil, proto.Err("forbidden", "you can't change that role")
	}
	if err := checkName(r.Name, 32); err != nil {
		return nil, err
	}
	if err := a.Store.UpdateRole(r); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "role.update", r.Name, "")
	a.pushStructure()
	return map[string]any{"role": r}, nil
}

func (a *App) roleDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		ID int64 `json:"id"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_ROLES); err != nil {
		return nil, err
	}
	old := a.findRole(req.ID)
	if old == nil || req.ID == 0 || !a.canManageRole(s, old.Position) {
		return nil, proto.Err("forbidden", "you can't delete that role")
	}
	if err := a.Store.DeleteRole(req.ID); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "role.delete", old.Name, "")
	a.pushStructure()
	return nil, nil
}

func (a *App) roleAssign(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Token  string `json:"token"`
		RoleID int64  `json:"role_id"`
		On     bool   `json:"on"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	target, err := tokenKey(req.Token)
	if err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_ROLES); err != nil {
		return nil, err
	}
	r := a.findRole(req.RoleID)
	if r == nil || r.ID == 0 || !(a.canManageRole(s, r.Position) || req.On && a.adminAtLevel(s, r.Position)) || !a.Store.IsMember(target) {
		return nil, proto.Err("forbidden", "you can't assign that role")
	}
	if err := a.Store.AssignRole(target, r.ID, req.On); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "role.assign", req.Token, fmt.Sprintf("%s %v", r.Name, req.On))
	a.pushStructure()
	return nil, nil
}

func (a *App) emojiCreate(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Name string `json:"name"`
		Hash string `json:"hash"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	if !emojiNameRE.MatchString(req.Name) {
		return nil, proto.Err("bad_name", "emoji names use a-z, 0-9 and _ (2..32)")
	}
	f := a.Store.File(req.Hash)
	if f == nil || !strings.HasPrefix(f.Mime, "image/") || f.Size > int64(a.C().Profiles.EmojiMaxKB)*1024 {
		return nil, proto.Err("bad_image", fmt.Sprintf("emoji must be an uploaded image up to %d KB", a.C().Profiles.EmojiMaxKB))
	}
	if a.Store.EmojiExists(req.Name) {
		return nil, proto.Err("exists", "an emoji with that name exists")
	}
	if err := a.Store.CreateEmoji(req.Name, req.Hash, s.Key()); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "emoji.create", req.Name, "")
	em, _ := a.Store.Emoji()
	a.Hub.BroadcastAll("emoji.update", map[string]any{"emoji": em})
	return nil, nil
}

func (a *App) emojiDelete(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Name string `json:"name"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	if err := a.Store.DeleteEmoji(req.Name); err != nil {
		return nil, err
	}
	a.Store.Audit(s.Key(), "emoji.delete", req.Name, "")
	em, _ := a.Store.Emoji()
	a.Hub.BroadcastAll("emoji.update", map[string]any{"emoji": em})
	return nil, nil
}

func (a *App) configGet(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	return map[string]any{"config": a.C(), "has_password": a.C().Join.PasswordHash != ""}, nil
}

func deepMerge(dst, src map[string]any) {
	for k, v := range src {
		if sm, ok := v.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				deepMerge(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
}

// MaxPowBits keeps joining possible within the handshake deadline on slow devices.
const MaxPowBits = 22

var (
	dirTagRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,19}$`)
	dirLangRE = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2})?$`)
)

// publicInviteOK: the listing's invite still exists and has no use limit or expiry.
func (a *App) publicInviteOK(code string) bool {
	if code == "" {
		return false
	}
	invs, err := a.Store.Invites()
	if err != nil {
		return false
	}
	for _, i := range invs {
		if i.Code == code {
			return i.MaxUses == 0 && i.ExpiresAt == 0
		}
	}
	return false
}

// Listing builds this server's signed directory listing; nil when not listed.
func (a *App) Listing() *directory.Listing {
	c := a.C()
	if !c.Directory.Listed || !a.publicInviteOK(c.Directory.Invite) {
		return nil
	}
	members := 0
	if ms, err := a.Store.Members(); err == nil {
		members = len(ms)
	}
	online := map[string]bool{}
	for _, s := range a.Hub.Sessions() {
		online[string(s.Key())] = true
	}
	m, o := directory.Round(members, len(online))
	icon := ""
	if ic := c.Server.Icon; ic != "" {
		if f := a.Store.File(ic); f != nil && f.Size <= 64<<10 {
			if b, err := os.ReadFile(a.Files.Path(ic)); err == nil {
				icon = "data:" + f.Mime + ";base64," + base64.StdEncoding.EncodeToString(b)
			}
		}
	}
	l := directory.Sign(a.Key, directory.Listing{Name: c.Server.Name, About: c.Directory.About, Tags: append([]string{}, c.Directory.Tags...), Lang: c.Directory.Lang,
		Members: m, Online: o, Link: a.InviteLink(c.Directory.Invite), Icon: icon, At: time.Now().UnixMilli()})
	return &l
}

var movedToRE = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}:[0-9]{1,5}$|^\[[0-9a-fA-F:]+\]:[0-9]{1,5}$`)

func validate(c *config.Config) error {
	d := &c.Directory
	if len([]rune(d.About)) > 300 {
		return fmt.Errorf("directory: the description can be up to 300 characters")
	}
	if len(d.Tags) > 5 {
		return fmt.Errorf("directory: up to 5 tags")
	}
	for i, t := range d.Tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if !dirTagRE.MatchString(t) {
			return fmt.Errorf("directory: tags are short words (letters, numbers, dashes; up to 20)")
		}
		d.Tags[i] = t
	}
	if d.Lang != "" && !dirLangRE.MatchString(d.Lang) {
		return fmt.Errorf("directory: language as a short code, for example en or de")
	}
	d.About = strings.Map(func(r rune) rune {
		if r == '\u2028' || r == '\u2029' || (r < 32 && r != '\n') {
			return -1
		}
		return r
	}, d.About)
	if m := c.Server.MovedTo; m != "" && !movedToRE.MatchString(m) {
		return fmt.Errorf("moved_to: enter host:port, for example friends.example.org:7700")
	}
	if len(c.AutoMod.Words) > 500 {
		return fmt.Errorf("automod: at most 500 blocked words")
	}
	for _, w := range c.AutoMod.Words {
		if utf8.RuneCountInString(w) > 100 {
			return fmt.Errorf("automod: a blocked word is longer than 100 characters")
		}
	}
	switch {
	case c.AutoMod.LinksNewMinutes < 0 || c.AutoMod.LinksNewMinutes > 7*24*60:
		return fmt.Errorf("automod: links_new_minutes must be 0..10080 (a week)")
	case c.AutoMod.MaxMentions < 0 || c.AutoMod.MaxMentions > 100:
		return fmt.Errorf("automod: max_mentions must be 0..100")
	case c.Join.PowBits < 0 || c.Join.PowBits > MaxPowBits:
		return fmt.Errorf("pow_bits must be 0..%d (higher would take too long on phones)", MaxPowBits)
	case strings.TrimSpace(c.Server.Name) == "" || utf8.RuneCountInString(c.Server.Name) > 64:
		return fmt.Errorf("server name must be 1..64 characters")
	case c.Limits.UploadMaxMB < 1 || c.Limits.UploadMaxMB > 4096:
		return fmt.Errorf("upload_max_mb must be 1..4096")
	case c.Limits.StorageQuotaGB <= 0:
		return fmt.Errorf("storage_quota_gb must be positive")
	case c.Limits.MsgBurst < 1 || c.Limits.MsgPerSec <= 0 || c.Limits.NewMemberMsgPerSec <= 0:
		return fmt.Errorf("rate limits must be positive")
	case c.Voice.DefaultBitrateKbps < 8 || c.Voice.DefaultBitrateKbps > 510:
		return fmt.Errorf("voice default bitrate must be 8..510 kbps")
	case c.Voice.MaxShareKbps < 500 || c.Voice.MaxShareKbps > 20000 || c.Voice.MaxStreams < 1 || c.Voice.MaxStreams > 16:
		return fmt.Errorf("screen share: 500..20000 kbps, 1..16 streams per channel")
	case c.DM.MaxMailboxOwners < 0 || c.DM.QuotaMBPerOwner < 1 || c.DM.QuotaMBPerOwner > 10240 || c.DM.KeepDays < 1 || c.DM.KeepDays > 365:
		return fmt.Errorf("DM mailbox limits: owners >= 0, 1..10240 MB each, kept 1..365 days")
	case c.DM.BlobMaxMB < 1 || c.DM.BlobMaxMB > c.DM.QuotaMBPerOwner:
		return fmt.Errorf("DM attachment limit must be 1 MB up to the per-member quota")
	case c.Limits.MaxMessageChars < 1 || c.Limits.MaxMessageChars > 20000:
		return fmt.Errorf("max_message_chars must be 1..20000")
	case c.Retention.MessageDays < 0:
		return fmt.Errorf("message_days must be >= 0")
	case c.TLS.Mode != "files" && c.TLS.Mode != "tailscale" && c.TLS.Mode != "self":
		return fmt.Errorf("tls mode must be files, tailscale or self")
	}
	return nil
}

// configSet applies a JSON patch to the config. Network/TLS/data settings take effect on restart.
func (a *App) configSet(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Patch    map[string]any `json:"patch"`
		Password *string        `json:"password"` // set join password; "" clears
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	if _, err := a.PatchConfig(s.Key(), a.Store.IsOwner(s.Key()), req.Patch, req.Password); err != nil {
		return nil, err
	}
	return map[string]any{"config": a.C()}, nil
}

// PatchConfig merges patch into the live config, validates, saves decibel.toml and applies it
// (Server settings in the app and the browser admin panel). Network/TLS/data keys: owner only.
func (a *App) PatchConfig(actor ed25519.PublicKey, owner bool, patch map[string]any, password *string) (*config.Config, error) {
	req := struct {
		Patch    map[string]any
		Password *string
	}{patch, password}
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	// Network, TLS and data-location settings can break the next restart: owner only.
	if !owner {
		if srv, ok := req.Patch["server"].(map[string]any); ok {
			for _, k := range []string{"listen", "public_host", "data_dir", "moved_to"} {
				if _, bad := srv[k]; bad {
					return nil, proto.Err("forbidden", "only the owner can change network and storage settings")
				}
			}
		}
		if _, bad := req.Patch["tls"]; bad {
			return nil, proto.Err("forbidden", "only the owner can change TLS settings")
		}
		if dir, ok := req.Patch["directory"].(map[string]any); ok {
			if _, bad := dir["listed"]; bad {
				return nil, proto.Err("forbidden", "only the owner can list the server in directories")
			}
		}
	}
	cur0 := a.C()
	b, _ := json.Marshal(cur0)
	cur := map[string]any{}
	json.Unmarshal(b, &cur)
	deepMerge(cur, req.Patch)
	b, _ = json.Marshal(cur)
	next := *cur0
	if err := json.Unmarshal(b, &next); err != nil {
		return nil, proto.Err("invalid", err.Error())
	}
	next.Join.PasswordHash = cur0.Join.PasswordHash
	if req.Password != nil {
		next.Join.PasswordHash = ""
		if *req.Password != "" {
			next.Join.PasswordHash = config.HashJoinPassword(*req.Password)
		}
	}
	if err := validate(&next); err != nil {
		return nil, proto.Err("invalid", err.Error())
	}
	// Listed: the listing hands out its own public invite (no limit, no expiry); made here once.
	if next.Directory.Listed && !a.publicInviteOK(next.Directory.Invite) {
		by := actor
		if len(by) == 0 {
			by = a.Key.Public().(ed25519.PublicKey) // changed from the config file / CLI: made by the server
		}
		code, err := a.Guard.CreateInvite(by, 0, 0, nil)
		if err != nil {
			return nil, err
		}
		next.Directory.Invite = code
	}
	// The icon must be a picture uploaded here (kind=icon goes through the flash check).
	if ic := next.Server.Icon; ic != "" && ic != cur0.Server.Icon {
		f := a.Store.File(ic)
		if f == nil || !strings.HasPrefix(f.Mime, "image/") {
			return nil, proto.Err("invalid", "server icon: upload a picture first")
		}
	}
	if a.CfgPath != "" {
		if err := next.Save(a.CfgPath); err != nil {
			return nil, err
		}
	}
	a.cfg.Store(&next)
	a.Hub.SetPowBits(next.Join.PowBits)
	a.Hub.SetName(next.Server.Name)
	a.Limiter.SetBurst(next.Limits.MsgBurst)
	a.Store.Audit(actor, "config.set", "", string(mustJSON(req.Patch)))
	a.Hub.BroadcastAll("server.update", map[string]any{"server": a.serverView()})
	if cur0.Voice.ScreenShare != next.Voice.ScreenShare || cur0.Voice.MaxShareKbps != next.Voice.MaxShareKbps || cur0.Voice.Soundboard != next.Voice.Soundboard {
		a.pushStructure() // stops shares when turned off; clients learn the new flag
	}
	return a.C(), nil
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// Cleanup removes what the retention settings say is too old, plus unused files. Runs hourly and
// from the admin panel's "Clean up now". Returns what it did, in plain words.
func (a *App) Cleanup() []string {
	var done []string
	say := func(f string, v ...any) {
		m := fmt.Sprintf(f, v...)
		log.Print(m)
		done = append(done, m)
	}
	if days := a.C().DM.KeepDays; days > 0 {
		cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
		if n, err := a.Store.PruneEnvelopes(cutoff); err == nil && n > 0 {
			say("dm: removed %d undelivered envelopes older than %d days", n, days)
		}
		if n := a.PruneBlobs(cutoff); n > 0 {
			say("dm: removed %d attachments older than %d days", n, days)
		}
	}
	if days := a.C().Retention.MessageDays; days > 0 {
		cutoff := time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
		if n, err := a.Store.PruneMessages(cutoff); err == nil && n > 0 {
			say("retention: removed %d messages older than %d days", n, days)
		}
	}
	if n, err := a.Files.GC(24 * time.Hour); err == nil && n > 0 {
		say("storage: removed %d unused files", n)
	}
	return done
}
