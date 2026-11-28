// Package discordimport copies a Discord server's structure into a Decibel server: categories,
// text/voice/forum channels (names, topics, slowmode, limits, order), roles (name, color, mapped
// permissions, order), channel permission overrides for roles, and custom emoji. Messages and
// members are NOT copied: people join with an invite and bring their own identity.
// Uses the host's own bot token (Discord's API); nothing goes anywhere else.
package discordimport

import (
	"encoding/base64"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"decibel/internal/files"
	"decibel/internal/perm"
	"decibel/internal/profile"
	"decibel/internal/store"
)

type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       int    `json:"color"`
	Position    int    `json:"position"`
	Permissions string `json:"permissions"`
	Managed     bool   `json:"managed"`
}
type Overwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"` // 0 role, 1 member
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}
type Channel struct {
	ID        string      `json:"id"`
	Type      int         `json:"type"`
	Name      string      `json:"name"`
	Topic     string      `json:"topic"`
	Position  int         `json:"position"`
	ParentID  string      `json:"parent_id"`
	Slowmode  int         `json:"rate_limit_per_user"`
	UserLimit int         `json:"user_limit"`
	Bitrate   int         `json:"bitrate"`
	Overwrite []Overwrite `json:"permission_overwrites"`
}
type Emoji struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Animated bool   `json:"animated"`
}
type Guild struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Roles  []Role  `json:"roles"`
	Emojis []Emoji `json:"emojis"`
}

type Client struct {
	Token string
	API   string // default https://discord.com/api/v10
	CDN   string // default https://cdn.discordapp.com
	HTTP  *http.Client
}

func (c *Client) get(ctx context.Context, url string, auth bool, out any, raw *[]byte) error {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	if auth {
		req.Header.Set("Authorization", "Bot "+c.Token)
	}
	req.Header.Set("User-Agent", "DiscordBot (decibel import, 1)")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return err
	}
	if res.StatusCode == 429 {
		return parse429(b)
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("discord answered %d for %s: %s", res.StatusCode, url, strings.TrimSpace(string(b[:min(len(b), 200)])))
	}
	if raw != nil {
		*raw = b
		return nil
	}
	return json.Unmarshal(b, out)
}

// Fetch reads the guild (roles, emoji) and its channels.
func (c *Client) Fetch(ctx context.Context, guildID string) (*Guild, []Channel, error) {
	api := c.API
	if api == "" {
		api = "https://discord.com/api/v10"
	}
	var g Guild
	if err := c.get(ctx, api+"/guilds/"+guildID, true, &g, nil); err != nil {
		return nil, nil, err
	}
	var chs []Channel
	if err := c.get(ctx, api+"/guilds/"+guildID+"/channels", true, &chs, nil); err != nil {
		return nil, nil, err
	}
	return &g, chs, nil
}

// Discord permission bits -> Decibel's.
var permMap = []struct {
	discord uint64
	ours    uint64
}{
	{1 << 10, perm.VIEW}, {1 << 11, perm.SEND}, {1 << 15, perm.ATTACH}, {1 << 6, perm.REACT}, {1 << 13, perm.MANAGE_MESSAGES},
	{1 << 1, perm.KICK}, {1 << 2, perm.BAN}, {1 << 40, perm.TIMEOUT}, {1 << 4, perm.MANAGE_CHANNELS}, {1 << 28, perm.MANAGE_ROLES},
	{1 << 5, perm.MANAGE_SERVER}, {1 << 7, perm.VIEW_AUDIT}, {1 << 20, perm.CONNECT}, {1 << 21, perm.SPEAK}, {1 << 22, perm.MUTE_MEMBERS},
	{1 << 23, perm.DEAFEN_MEMBERS}, {1 << 24, perm.MOVE_MEMBERS}, {1 << 33, perm.CREATE_EVENTS}, {1 << 44, perm.CREATE_EVENTS},
	{1 << 9, perm.STREAM}, {1 << 17, perm.MENTION_EVERYONE}, {1 << 3, perm.ADMIN},
}

func MapPerms(s string) uint64 {
	d, _ := strconv.ParseUint(s, 10, 64)
	var out uint64
	for _, m := range permMap {
		if d&m.discord != 0 {
			out |= m.ours
		}
	}
	return out
}

func kindOf(t int) string {
	switch t {
	case 0, 5: // text, announcement
		return "text"
	case 2, 13: // voice, stage
		return "voice"
	case 4:
		return "category"
	case 15: // forum
		return "forum"
	}
	return ""
}

var nonName = regexp.MustCompile(`[^a-z0-9_]+`)

// Plan describes what Apply would create (for the dry run).
type Plan struct {
	Guild    string   `json:"guild"`
	Roles    []string `json:"roles"`
	Channels []string `json:"channels"`
	Emoji    []string `json:"emoji"`
	Skipped  []string `json:"skipped"`
}

func MakePlan(g *Guild, chs []Channel) Plan {
	p := Plan{Guild: g.Name}
	for _, r := range sortedRoles(g) {
		p.Roles = append(p.Roles, r.Name)
	}
	for _, c := range sortedChannels(chs) {
		if k := kindOf(c.Type); k != "" {
			p.Channels = append(p.Channels, k+" "+c.Name)
		} else {
			p.Skipped = append(p.Skipped, fmt.Sprintf("channel %q (type %d)", c.Name, c.Type))
		}
	}
	for _, e := range g.Emojis {
		p.Emoji = append(p.Emoji, emojiName(e.Name))
	}
	return p
}

// Roles to copy, lowest first: not @everyone (its permissions map onto Decibel's @everyone) and
// not bot-managed roles.
func sortedRoles(g *Guild) []Role {
	var out []Role
	for _, r := range g.Roles {
		if r.ID != g.ID && !r.Managed {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

// Categories first (their children need them), then by position.
func sortedChannels(chs []Channel) []Channel {
	out := append([]Channel{}, chs...)
	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := out[i].Type == 4, out[j].Type == 4
		if ci != cj {
			return ci
		}
		return out[i].Position < out[j].Position
	})
	return out
}

func emojiName(n string) string {
	s := nonName.ReplaceAllString(strings.ToLower(n), "_")
	if len(s) < 2 {
		s += "_e"
	}
	if len(s) > 32 {
		s = s[:32]
	}
	return s
}

// Apply creates everything in the store. by = the key recorded as creator (the server's key).
func (c *Client) Apply(ctx context.Context, st *store.Store, fl *files.Files, by ed25519.PublicKey, g *Guild, chs []Channel, logf func(string, ...any)) (map[string]int64, error) {
	// @everyone: Discord's permissions for everyone become ours (same meaning).
	roleMap := map[string]int64{g.ID: 0}
	for _, r := range g.Roles {
		if r.ID == g.ID {
			if rs, err := st.Roles(); err == nil {
				for _, x := range rs {
					if x.ID == 0 {
						x.Perms = MapPerms(r.Permissions) &^ perm.ADMIN
						st.UpdateRole(x)
					}
				}
			}
		}
	}
	existing, _ := st.Roles()
	pos := 0
	for _, r := range existing {
		pos = max(pos, r.Position)
	}
	for _, r := range sortedRoles(g) {
		pos++
		color := ""
		if r.Color != 0 {
			color = fmt.Sprintf("#%06x", r.Color)
		}
		id, err := st.CreateRole(r.Name, color, pos)
		if err != nil {
			return nil, fmt.Errorf("role %s: %w", r.Name, err)
		}
		st.UpdateRole(store.Role{ID: id, Name: r.Name, Color: color, Position: pos, Perms: MapPerms(r.Permissions)})
		roleMap[r.ID] = id
		logf("role %s", r.Name)
	}
	chMap := map[string]int64{}
	for i, d := range sortedChannels(chs) {
		k := kindOf(d.Type)
		if k == "" {
			logf("skipped %s (a kind Decibel doesn't have)", d.Name)
			continue
		}
		c := store.Channel{Kind: k, Name: d.Name, Topic: d.Topic, Position: i}
		if r := []rune(c.Topic); len(r) > 1024 {
			c.Topic = string(r[:1024])
		}
		if p, ok := chMap[d.ParentID]; ok && k != "category" {
			c.ParentID = &p
		}
		if k == "text" || k == "forum" {
			c.SlowmodeSec = min(d.Slowmode, 21600)
		}
		if k == "voice" {
			c.UserLimit = min(d.UserLimit, 99)
			c.BitrateKbps = min(d.Bitrate/1000, 510)
		}
		id, err := st.CreateChannel(c)
		if err != nil {
			return chMap, fmt.Errorf("channel %s: %w", d.Name, err)
		}
		chMap[d.ID] = id
		for _, o := range d.Overwrite {
			rid, ok := roleMap[o.ID]
			if o.Type != 0 || !ok {
				continue // member-specific overrides don't carry over (members aren't copied)
			}
			st.SetOverride(store.Override{ChannelID: id, RoleID: rid, Allow: MapPerms(o.Allow), Deny: MapPerms(o.Deny)})
		}
		logf("%s %s", k, d.Name)
	}
	cdn := c.CDN
	if cdn == "" {
		cdn = "https://cdn.discordapp.com"
	}
	for _, e := range g.Emojis {
		ext := "png"
		if e.Animated {
			ext = "gif"
		}
		var b []byte
		if err := c.get(ctx, fmt.Sprintf("%s/emojis/%s.%s", cdn, e.ID, ext), false, nil, &b); err != nil {
			logf("emoji %s: %v", e.Name, err)
			continue
		}
		if err := profile.CheckAnimation(b); err != nil {
			logf("emoji %s skipped: it flashes", e.Name)
			continue
		}
		f, err := fl.Put(by, strings.NewReader(string(b)), 512<<10)
		if err != nil {
			logf("emoji %s: %v", e.Name, err)
			continue
		}
		if err := st.CreateEmoji(emojiName(e.Name), f.Hash, by); err != nil {
			logf("emoji %s: %v", e.Name, err)
			continue
		}
		logf("emoji :%s:", emojiName(e.Name))
	}
	return chMap, nil
}

// BotID reads the bot's user id from its token (the first part is the id in base64), so the admin
// panel can offer the "add the bot to your Discord server" link. "" when it doesn't look like one.
func BotID(token string) string {
	first, _, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return ""
	}
	for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.StdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(first); err == nil && len(b) >= 15 && len(b) <= 20 && allDigits(b) {
			return string(b)
		}
	}
	return ""
}

func allDigits(b []byte) bool {
	for _, c := range b {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
