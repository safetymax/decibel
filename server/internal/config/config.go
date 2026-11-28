// Package config loads and saves decibel.toml, the single file that holds every
// host-adjustable server setting. The admin UI edits the same file.
package config

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/crypto/argon2"
)

type Config struct {
	Server    Server    `toml:"server" json:"server"`
	TLS       TLS       `toml:"tls" json:"tls"`
	Join      Join      `toml:"join" json:"join"`
	Limits    Limits    `toml:"limits" json:"limits"`
	Profiles  Profiles  `toml:"profiles" json:"profiles"`
	Retention Retention `toml:"retention" json:"retention"`
	Label     Label     `toml:"label" json:"label"`
	Network   Network   `toml:"network" json:"network"`
	Voice     Voice     `toml:"voice" json:"voice"`
	DM        DM        `toml:"dm" json:"dm"`
	Chat      Chat      `toml:"chat" json:"chat"`
	AutoMod   AutoMod   `toml:"automod" json:"automod"`
	Admin     Admin     `toml:"admin" json:"admin"`
	MusicBot  MusicBot  `toml:"musicbot" json:"musicbot"`
	HelperBot HelperBot `toml:"helperbot" json:"helperbot"`
	Directory Directory `toml:"directory" json:"directory"`
}

// Directory: listing this server in community directories (lists anyone can run; Decibel has no
// official one). Off by default. When on, /api/listing answers with a listing signed by the server key.
type Directory struct {
	Listed bool     `toml:"listed" json:"listed"`
	About  string   `toml:"about" json:"about"`
	Tags   []string `toml:"tags" json:"tags"`
	Lang   string   `toml:"lang" json:"lang"`
	// Invite: the public invite the listing hands out (made by the server when listing is turned on).
	Invite string `toml:"invite" json:"invite"`
}

// Admin: the browser admin panel (/admin). Sign-in only with a one-time link (from the app or
// `decibel admin-link`). LocalListen also serves the panel over plain HTTP on this machine only,
// so the host's own browser needs no certificate (empty = off).
type Admin struct {
	Enabled     bool   `toml:"enabled" json:"enabled"`
	LocalListen string `toml:"local_listen" json:"local_listen"`
	// DailyBackup makes a backup zip in data/backups once a day; BackupKeep = how many to keep.
	DailyBackup bool `toml:"daily_backup" json:"daily_backup"`
	BackupKeep  int  `toml:"backup_keep" json:"backup_keep"`
}

type Chat struct {
	// LinkPreviews: the server fetches link previews (title, text, image) so members' IPs stay private.
	LinkPreviews bool `toml:"link_previews" json:"link_previews"`
	// KeepEditHistory keeps earlier versions of edited messages; members can see them (off by default).
	KeepEditHistory bool `toml:"keep_edit_history" json:"keep_edit_history"`
}

// AutoMod: simple rules the server checks before a message is posted (moderators are exempt). A
// blocked message is not stored; the writer is told why; the audit log notes it.
type AutoMod struct {
	// Words: blocked words or phrases, matched as whole words, case does not matter.
	Words []string `toml:"words" json:"words"`
	// LinksNewMinutes: members who joined less than this many minutes ago can't post links (0 = off).
	LinksNewMinutes int `toml:"links_new_minutes" json:"links_new_minutes"`
	// MaxMentions: more different people mentioned in one message is blocked (0 = off).
	MaxMentions int `toml:"max_mentions" json:"max_mentions"`
}

// DM: encrypted DM mailboxes this server volunteers to keep for its members. The server can't read them.
type DM struct {
	Mailboxes        bool `toml:"mailboxes" json:"mailboxes"`
	MaxMailboxOwners int  `toml:"max_mailbox_owners" json:"max_mailbox_owners"`
	QuotaMBPerOwner  int  `toml:"quota_mb_per_owner" json:"quota_mb_per_owner"`
	KeepDays         int  `toml:"keep_days" json:"keep_days"`
	// BlobMaxMB: largest encrypted DM attachment (counts against the owner's quota).
	BlobMaxMB int `toml:"blob_max_mb" json:"blob_max_mb"`
}

type Voice struct {
	// Enabled turns on voice channels (UDP on the listen port).
	Enabled bool `toml:"enabled" json:"enabled"`
	// DefaultBitrateKbps is the cap for voice channels that don't set their own (8..510).
	DefaultBitrateKbps int `toml:"default_bitrate_kbps" json:"default_bitrate_kbps"`
	// Announce lists extra IP addresses to offer for voice (e.g. the public IP when port forwarding by hand).
	Announce []string `toml:"announce" json:"announce"`
	// ScreenShare lets people in voice share a screen or window (watchers opt in per stream).
	ScreenShare bool `toml:"screen_share" json:"screen_share"`
	// MaxShareKbps caps one screen share's video bitrate (500..20000).
	MaxShareKbps int `toml:"max_share_kbps" json:"max_share_kbps"`
	// MaxStreams is how many people may share at once in one voice channel (1..16).
	MaxStreams int `toml:"max_streams" json:"max_streams"`
	// Soundboard lets people in voice play short sounds (5 s, loudness-checked; every listener can
	// turn them down or off). Off until the host turns it on.
	Soundboard bool `toml:"soundboard" json:"soundboard"`
}

// MusicBot is Decibel's built-in music bot (internal/musicbot): plays YouTube audio in voice channels.
type MusicBot struct {
	// Enabled starts the bot (it joins the server as a member named Name the first time).
	Enabled bool `toml:"enabled" json:"enabled"`
	// Name shown for the bot (default "Music").
	Name string `toml:"name" json:"name"`
	// YTDLPPath: use this yt-dlp instead of downloading one (empty = installed one or download).
	// Only in decibel.toml on the server computer: it names a program the server runs, so no remote
	// settings call (client or admin panel) can see or change it (json "-").
	YTDLPPath string `toml:"ytdlp_path" json:"-"`
}

// HelperBot is Decibel's built-in helper bot (internal/helperbot): reminders, role buttons, welcome.
type HelperBot struct {
	Enabled bool   `toml:"enabled" json:"enabled"`
	Name    string `toml:"name" json:"name"` // default "Helper"
}

type Network struct {
	// PortMapping asks the home router to forward the listen port (UPnP / NAT-PMP). Opt-out.
	PortMapping bool `toml:"port_mapping" json:"port_mapping"`
}

type Server struct {
	Name        string `toml:"name" json:"name"`
	Description string `toml:"description" json:"description"`
	// Icon is the hash of an uploaded picture (kind=icon) shown in the server list. Empty = initials.
	Icon string `toml:"icon" json:"icon"`
	Listen      string `toml:"listen" json:"listen"`
	PublicHost  string `toml:"public_host" json:"public_host"`
	// MovedTo: "host:port" this server moved to (decibel backup/restore keeps the key). Apps that
	// connect here switch over by themselves, but only when the new address shows the same fingerprint.
	MovedTo string `toml:"moved_to" json:"moved_to"`
	DataDir     string `toml:"data_dir" json:"data_dir"`
	// ServeWebClient also serves the web client at this server's address. Off by default:
	// users run the client on their own device. Only for hosting your own client (home server, cloud).
	ServeWebClient bool `toml:"serve_web_client" json:"serve_web_client"`
}

type TLS struct {
	Mode     string `toml:"mode" json:"mode"` // "files" | "tailscale" | "self"
	CertFile string `toml:"cert_file" json:"cert_file"`
	KeyFile  string `toml:"key_file" json:"key_file"`
}

// Source says where the TLS certificate comes from: "tailscale", "files" (a CA certificate on disk),
// "self" (made from the identity key; desktop app only) or "none" (plain HTTP, --dev on loopback).
// Mode "files" without files falls back to "self" so a fresh server works out of the box.
func (t TLS) Source(dev bool) string {
	switch {
	case t.Mode == "tailscale":
		return "tailscale"
	case t.Mode == "self":
		return "self"
	case t.CertFile != "" && t.KeyFile != "":
		return "files"
	case dev:
		return "none"
	default:
		return "self"
	}
}

type Join struct {
	InviteOnly   bool   `toml:"invite_only" json:"invite_only"`
	PasswordHash string `toml:"password_hash" json:"-"`
	PowBits      int    `toml:"pow_bits" json:"pow_bits"`
	Rules        string `toml:"rules" json:"rules"`
	RequireRules bool   `toml:"require_rules" json:"require_rules"`
}

type Limits struct {
	UploadMaxMB         int     `toml:"upload_max_mb" json:"upload_max_mb"`
	UploadMBPerHour     int     `toml:"upload_mb_per_hour" json:"upload_mb_per_hour"`
	StorageQuotaGB      float64 `toml:"storage_quota_gb" json:"storage_quota_gb"`
	MsgBurst            int     `toml:"msg_burst" json:"msg_burst"`
	MsgPerSec           float64 `toml:"msg_per_sec" json:"msg_per_sec"`
	NewMemberMinutes    int     `toml:"new_member_minutes" json:"new_member_minutes"`
	NewMemberMsgPerSec  float64 `toml:"new_member_msg_per_sec" json:"new_member_msg_per_sec"`
	MaxMessageChars     int     `toml:"max_message_chars" json:"max_message_chars"`
}

type Profiles struct {
	AvatarMaxKB       int `toml:"avatar_max_kb" json:"avatar_max_kb"`
	BannerMaxKB       int `toml:"banner_max_kb" json:"banner_max_kb"`
	EffectAssetsMaxKB int `toml:"effect_assets_max_kb" json:"effect_assets_max_kb"`
	EmojiMaxKB        int `toml:"emoji_max_kb" json:"emoji_max_kb"`
}

type Retention struct {
	MessageDays int `toml:"message_days" json:"message_days"`
}

type Label struct {
	LogsIPs      bool `toml:"logs_ips" json:"logs_ips"`
	ModLogPublic bool `toml:"mod_log_public" json:"mod_log_public"`
}

func Defaults() *Config {
	return &Config{
		Server: Server{Name: "Decibel Server", Listen: "0.0.0.0:7700", DataDir: "./data"},
		TLS:    TLS{Mode: "files"},
		Join:   Join{InviteOnly: true, PowBits: 18, RequireRules: true},
		Limits: Limits{UploadMaxMB: 25, UploadMBPerHour: 200, StorageQuotaGB: 2, MsgBurst: 5, MsgPerSec: 1,
			NewMemberMinutes: 10, NewMemberMsgPerSec: 0.2, MaxMessageChars: 4000},
		Profiles: Profiles{AvatarMaxKB: 2048, BannerMaxKB: 4096, EffectAssetsMaxKB: 2048, EmojiMaxKB: 256},
		Network:  Network{PortMapping: true},
		Voice:    Voice{Enabled: true, DefaultBitrateKbps: 128, ScreenShare: true, MaxShareKbps: 8000, MaxStreams: 4},
		Chat:     Chat{LinkPreviews: true},
		DM:       DM{Mailboxes: true, MaxMailboxOwners: 200, QuotaMBPerOwner: 50, KeepDays: 30, BlobMaxMB: 25},
		Admin:    Admin{Enabled: true, LocalListen: "127.0.0.1:7701", DailyBackup: true, BackupKeep: 7},
	}
}

// Load reads path; a missing file is created with defaults.
func Load(path string) (*Config, error) {
	c := Defaults()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, c.Save(path)
	}
	if err != nil {
		return nil, err
	}
	if err := toml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save writes atomically (temp file + rename).
func (c *Config) Save(path string) error {
	b, err := toml.Marshal(c)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".decibel-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

const argonTime, argonMem, argonThreads = 3, 64 * 1024, 1

// HashJoinPassword returns an argon2id PHC string.
func HashJoinPassword(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	h := argon2.IDKey([]byte(pw), salt, argonTime, argonMem, argonThreads, 32)
	e := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMem, argonTime, argonThreads, e.EncodeToString(salt), e.EncodeToString(h))
}

// CheckJoinPassword reports whether pw matches; no hash set means no password required.
func (c *Config) CheckJoinPassword(pw string) bool {
	if c.Join.PasswordHash == "" {
		return true
	}
	parts := strings.Split(c.Join.PasswordHash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	e := base64.RawStdEncoding
	salt, err1 := e.DecodeString(parts[4])
	want, err2 := e.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}
