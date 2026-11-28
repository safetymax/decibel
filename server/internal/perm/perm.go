// Package perm computes effective permissions (Discord-like model):
// base = OR of held roles; then channel overrides: @everyone deny/allow,
// then all other held roles' denies, then their allows.
package perm

const (
	VIEW uint64 = 1 << iota
	SEND
	ATTACH
	REACT
	MANAGE_MESSAGES
	KICK
	BAN
	TIMEOUT
	MANAGE_CHANNELS
	MANAGE_ROLES
	MANAGE_SERVER
	VIEW_AUDIT
	CONNECT
	SPEAK
	MUTE_MEMBERS
	DEAFEN_MEMBERS
	MOVE_MEMBERS
	CREATE_EVENTS
	// STREAM: share a screen in voice (watching only needs CONNECT).
	STREAM
	// MENTION_EVERYONE: @everyone / @here notify the whole channel (off for @everyone by default).
	MENTION_EVERYONE
	// START_ACTIVITY: start an app (e.g. Watch Together) in a voice room (everyone can by default).
	START_ACTIVITY
	ADMIN uint64 = 1 << 63
	All          = ^uint64(0)

	EveryoneDefault = VIEW | SEND | ATTACH | REACT | CONNECT | SPEAK | CREATE_EVENTS | STREAM | START_ACTIVITY
)

type Role struct {
	ID       int64
	Position int
	Perms    uint64
}

type Override struct {
	RoleID      int64
	Allow, Deny uint64
}

// Effective returns the permission bits; roles must include @everyone (ID 0) and only roles the member holds.
func Effective(owner bool, roles []Role, overrides []Override) uint64 {
	if owner {
		return All
	}
	var p uint64
	held := map[int64]bool{}
	for _, r := range roles {
		p |= r.Perms
		held[r.ID] = true
	}
	if p&ADMIN != 0 {
		return All
	}
	for _, o := range overrides {
		if o.RoleID == 0 {
			p = (p &^ o.Deny) | o.Allow
		}
	}
	var allow, deny uint64
	for _, o := range overrides {
		if o.RoleID != 0 && held[o.RoleID] {
			allow |= o.Allow
			deny |= o.Deny
		}
	}
	return (p &^ deny) | allow
}

// Highest returns the top role position (for "can't moderate equal or higher" checks).
func Highest(roles []Role) int {
	h := 0
	for _, r := range roles {
		if r.Position > h {
			h = r.Position
		}
	}
	return h
}
