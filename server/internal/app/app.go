// Package app wires the server together: it implements hub.Policy and
// registers every protocol handler on top of store, guard, perm and files.
package app

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"decibel/internal/apps"
	"decibel/internal/config"
	"decibel/internal/files"
	"decibel/internal/guard"
	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/portmap"
	"decibel/internal/preview"
	"decibel/internal/proto"
	"decibel/internal/store"
	"decibel/internal/voice"
)

type App struct {
	actOnce    sync.Once
	activity   *activities
	status     *statuses
	statusOnce sync.Once
	// builtinBots: keys of the server's own bots (music, helper): not slowed down like new members
	builtinBots sync.Map
	// live app state + voice activities (appstate.go)
	appMu     sync.Mutex
	appStates map[string]*appState
	voiceActs map[int64]*voiceAct
	cfg        atomic.Pointer[config.Config] // immutable snapshot; config.set swaps it
	CfgPath    string
	Store      *store.Store
	Hub        *hub.Hub
	Guard      *guard.Guard
	Files      *files.Files
	Apps       *apps.Apps
	Limiter    *guard.Limiter
	Key        ed25519.PrivateKey
	FP         string
	Dev        bool
	// PortMap is the router port mapping (nil when off: config, --dev, Tailscale or loopback).
	PortMap *portmap.Service
	// Previews fetches link previews for members.
	Previews *preview.Fetcher
	// Voice is the voice relay (nil until EnableVoice).
	Voice *voice.SFU

	cfgMu    sync.Mutex
	slowMu   sync.Mutex
	hookRate hookRate
	linkQ    linkQueue
	lastSent map[string]time.Time // channel|key -> last message (slowmode)
	mux      *http.ServeMux
}

func New(cfg *config.Config, cfgPath string, st *store.Store, key ed25519.PrivateKey) (*App, error) {
	a := &App{CfgPath: cfgPath, Store: st, Key: key, FP: ident.Fingerprint(key.Public().(ed25519.PublicKey)),
		Limiter: guard.NewLimiter(cfg.Limits.MsgBurst, nil), lastSent: map[string]time.Time{}}
	a.cfg.Store(cfg)
	a.Guard = &guard.Guard{Conf: a.C, Store: st}
	a.Guard.SharedBan = a.sharedBanCheck
	a.Files = &files.Files{Dir: filepath.Join(cfg.Server.DataDir, "files"), Store: st,
		Quota:      func() int64 { return int64(a.C().Limits.StorageQuotaGB * (1 << 30)) },
		UserBudget: func() int64 { return int64(a.C().Limits.UploadMBPerHour) << 20 },
		Keep: func() []string {
			if ic := a.C().Server.Icon; ic != "" {
				return []string{ic}
			}
			return nil
		}}
	a.Hub = hub.New(key, cfg.Server.Name, cfg.Join.PowBits, a)
	if err := a.seedDefaults(); err != nil {
		return nil, err
	}
	a.Apps = apps.New(filepath.Join(cfg.Server.DataDir, "apps"))
	a.registerChat()
	a.registerApps()
	a.registerModeration()
	a.registerImported()
	a.registerReports()
	a.registerOnboarding()
	a.registerScheduled()
	a.startBanFollows()
	a.registerLinks()
	a.registerOwners()
	a.registerSaved()
	a.registerWiki()
	a.registerStage()
	a.registerClips()
	a.registerAdmin()
	a.registerProfile()
	a.registerVoice()
	a.registerSounds()
	a.registerWebhooks()
	a.registerSearch()
	a.registerDM()
	a.registerEvents()
	a.Hub.Register("activity.set", a.activitySet)
	a.Hub.Register("status.set", a.statusSet)
	a.Previews = preview.New()
	a.Hub.Register("link.preview", a.linkPreview)
	a.mux = http.NewServeMux()
	a.mux.Handle("/ws", a.Hub)
	return a, nil
}

// C returns the current config snapshot. Treat it as read-only outside tests.
func (a *App) C() *config.Config { return a.cfg.Load() }

// Handler is the HTTP entry point (web routes are added by the web package via Mux).
func (a *App) Handler() http.Handler { return a.mux }
func (a *App) Mux() *http.ServeMux   { return a.mux }

func (a *App) seedDefaults() error {
	chs, err := a.Store.Channels()
	if err != nil || len(chs) > 0 {
		return err
	}
	cat, err := a.Store.CreateChannel(store.Channel{Kind: "category", Name: "Text channels"})
	if err != nil {
		return err
	}
	if _, err = a.Store.CreateChannel(store.Channel{Kind: "text", Name: "general", ParentID: &cat, Position: 1}); err != nil {
		return err
	}
	vcat, err := a.Store.CreateChannel(store.Channel{Kind: "category", Name: "Voice channels", Position: 2})
	if err != nil {
		return err
	}
	_, err = a.Store.CreateChannel(store.Channel{Kind: "voice", Name: "Lounge", ParentID: &vcat, Position: 1})
	return err
}

// ---- hub.Policy ----

func (a *App) Admit(s *hub.Session, join *proto.Join, ch []byte) error {
	if err := a.Guard.Admit(s.Key(), join, ch); err != nil {
		return err
	}
	if join != nil {
		if m, _ := a.Store.Member(s.Key()); m != nil {
			a.Hub.BroadcastAll("members.update", map[string]any{"member": a.memberView(*m)})
		}
	}
	return nil
}

func (a *App) Welcome(s *hub.Session) any {
	chs, _ := a.Store.Channels()
	roles, _ := a.Store.Roles()
	members, _ := a.Store.Members()
	emoji, _ := a.Store.Emoji()
	views := make([]any, 0, len(members))
	for _, m := range members {
		views = append(views, a.memberView(m))
	}
	perms := map[int64]string{}
	visible := []store.Channel{}
	for _, c := range chs {
		p := a.Perms(s.Key(), c.ID)
		if p&perm.VIEW != 0 {
			visible = append(visible, c)
			perms[c.ID] = u64(p)
		}
	}
	me, _ := a.Store.Member(s.Key())
	you := map[string]any{"token": ident.AccountToken(s.Key()), "perms": u64(a.Perms(s.Key(), 0))}
	if me != nil {
		you["owner"], you["roles"], you["joined_at"] = me.Owner, me.Roles, me.JoinedAt
		if me.Owner {
			you["notices"] = a.OwnerNotices()
		}
	}
	out := map[string]any{
		"server":   a.serverView(),
		"you":      you,
		"channels": visible,
		"perms":    perms,
		"roles":    roles,
		"members":  views,
		"emoji":    emoji,
		"online":   a.onlineTokens(ident.AccountToken(s.Key())),
		"raid":     a.Store.Meta("raid") == "1",
	}
	vs := map[int64][]voice.Participant{}
	for ch, ps := range a.voiceWelcome() {
		if _, ok := perms[ch]; ok {
			vs[ch] = ps
		}
	}
	out["voice"] = vs
	acts := map[int64]*voiceAct{}
	for ch, act := range a.voiceActivities() {
		if _, ok := perms[ch]; ok {
			acts[ch] = act
		}
	}
	out["voice_activities"] = acts
	out["voice_enabled"] = a.Voice != nil && a.C().Voice.Enabled
	out["voice_default_kbps"] = a.C().Voice.DefaultBitrateKbps
	out["screen_share"] = a.Voice != nil && a.C().Voice.Enabled && a.C().Voice.ScreenShare
	out["screen_max_kbps"] = a.C().Voice.MaxShareKbps
	out["dm_mailboxes"] = a.C().DM.Mailboxes
	out["link_previews"] = a.C().Chat.LinkPreviews
	out["soundboard"] = a.Voice != nil && a.C().Voice.Enabled && a.C().Voice.Soundboard
	if sounds, err := a.Store.Sounds(); err == nil {
		out["sounds"] = sounds
	}
	out["edit_history"] = a.C().Chat.KeepEditHistory
	last := map[int64]int64{}
	for ch, id := range a.Store.LastMessageIDs() {
		if _, ok := perms[ch]; ok {
			last[ch] = id
		}
	}
	out["last_msg"] = last
	out["events"] = a.visibleEvents(s)
	out["activities"] = a.activitySnapshot()
	out["statuses"] = a.statusSnapshot()
	if a.Perms(s.Key(), 0)&(perm.MANAGE_CHANNELS|perm.MANAGE_ROLES) != 0 {
		out["overrides"] = a.Store.AllOverrides()
	}
	return out
}

func (a *App) CanView(k ed25519.PublicKey, channelID int64) bool {
	if channelID == 0 {
		return a.Store.IsMember(k)
	}
	return a.Perms(k, channelID)&perm.VIEW != 0
}

// MarkBuiltinBot tells the server a key belongs to one of its own built-in bots (internal/builtinbot).
func (a *App) MarkBuiltinBot(pub ed25519.PublicKey) { a.builtinBots.Store(string(pub), true) }

func (a *App) Closed(s *hub.Session) {
	a.dropViewer(s)
	if a.Voice != nil {
		a.Voice.Orphan(ident.AccountToken(s.Key()), s)
	}
}

// Presence broadcasts online/offline; the hub calls it in order, once per transition.
func (a *App) Presence(k ed25519.PublicKey, online bool) {
	a.Hub.BroadcastAll("presence", map[string]any{"token": ident.AccountToken(k), "online": online})
	if !online {
		a.clearStatus(ident.AccountToken(k))
		a.clearActivity(ident.AccountToken(k))
	}
}

// ---- helpers ----

func u64(p uint64) string { return strconv.FormatUint(p, 10) }

func (a *App) serverView() map[string]any {
	return map[string]any{"name": a.C().Server.Name, "description": a.C().Server.Description, "icon": a.C().Server.Icon, "fingerprint": a.FP,
		"rules": a.C().Join.Rules, "limits": a.C().Limits, "profiles": a.C().Profiles, "moved_to": a.C().Server.MovedTo}
}

func (a *App) memberView(m store.Member) map[string]any {
	v := map[string]any{"token": m.Token, "joined_at": m.JoinedAt, "owner": m.Owner, "roles": m.Roles, "timeout_until": m.TimeoutUntil}
	if m.Profile != "" {
		v["profile"] = m.Profile
		v["profile_sig"] = proto.B64(m.ProfileSig)
	}
	return v
}

// onlineTokens lists connected members plus extra (the session being welcomed is not registered yet).
func (a *App) onlineTokens(extra ...string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, t := range extra {
		seen[t] = true
		out = append(out, t)
	}
	for _, s := range a.Hub.Sessions() {
		t := ident.AccountToken(s.Key())
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// roleSet returns @everyone plus the member's roles.
func (a *App) roleSet(k ed25519.PublicKey) (owner bool, roles []perm.Role) {
	m, _ := a.Store.Member(k)
	if m == nil {
		return false, nil
	}
	all, _ := a.Store.Roles()
	held := map[int64]bool{0: true}
	for _, id := range m.Roles {
		held[id] = true
	}
	for _, r := range all {
		if held[r.ID] {
			roles = append(roles, perm.Role{ID: r.ID, Position: r.Position, Perms: r.Perms})
		}
	}
	return m.Owner, roles
}

// Perms returns effective permissions in a channel (0 = server level).
func (a *App) Perms(k ed25519.PublicKey, channelID int64) uint64 {
	owner, roles := a.roleSet(k)
	if roles == nil {
		return 0
	}
	var ovs []perm.Override
	if channelID != 0 {
		for _, o := range a.Store.Overrides(channelID) {
			ovs = append(ovs, perm.Override{RoleID: o.RoleID, Allow: o.Allow, Deny: o.Deny})
		}
	}
	return perm.Effective(owner, roles, ovs)
}

func (a *App) need(k ed25519.PublicKey, channelID int64, bits uint64) error {
	if a.Perms(k, channelID)&bits != bits {
		return proto.Err("forbidden", "you don't have permission to do that")
	}
	return nil
}

// outranks: actor may act on target (owner always; never on owner; strictly higher top role).
func (a *App) outranks(actor, target ed25519.PublicKey) bool {
	if bytes.Equal(actor, target) {
		return false
	}
	ao, ar := a.roleSet(actor)
	to, tr := a.roleSet(target)
	if to {
		return false
	}
	if ao {
		return true
	}
	return perm.Highest(ar) > perm.Highest(tr)
}

func parse(d json.RawMessage, v any) error {
	if len(d) == 0 {
		d = []byte("{}")
	}
	if err := json.Unmarshal(d, v); err != nil {
		return proto.Err("bad_request", err.Error())
	}
	return nil
}

func tokenKey(tok string) (ed25519.PublicKey, error) {
	k, err := ident.ParseAccountToken(tok)
	if err != nil {
		return nil, proto.Err("bad_request", "bad token")
	}
	return k, nil
}

// pushPermsChanged tells every session to refresh (roles/overrides changed).
// StructureChanged tells every connected member to reload channels, roles and emoji (after the
// admin panel changed them outside a member request, e.g. the Discord import).
func (a *App) StructureChanged() {
	a.pushStructure()
	if em, err := a.Store.Emoji(); err == nil {
		a.Hub.BroadcastAll("emoji.update", map[string]any{"emoji": em})
	}
}

func (a *App) pushStructure() {
	a.voiceSweep()
	for _, s := range a.Hub.Sessions() {
		s.Send("state.refresh", a.Welcome(s))
	}
}
