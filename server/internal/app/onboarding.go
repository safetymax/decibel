package app

// Onboarding questions (community roadmap): the host asks new members a few questions ("Which games
// do you play?"); each answer can give a role, and roles open channels. Members can skip it and
// change their picks later. Only harmless roles can be handed out this way (no moderation rights).
// Stored as JSON in meta "onboarding"; a member's picks in meta "onboarded:<token>".

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"decibel/internal/hub"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/proto"
)

type obOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	RoleID int64  `json:"role_id,string"`
}
type obQuestion struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Multi   bool       `json:"multi"`
	Options []obOption `json:"options"`
}
type onboarding struct {
	Enabled   bool         `json:"enabled"`
	Welcome   string       `json:"welcome"`
	Questions []obQuestion `json:"questions"`
}

// Rights a role handed out by onboarding must not carry.
const obUnsafe = perm.MANAGE_MESSAGES | perm.KICK | perm.BAN | perm.TIMEOUT | perm.MANAGE_CHANNELS | perm.MANAGE_ROLES |
	perm.MANAGE_SERVER | perm.VIEW_AUDIT | perm.MUTE_MEMBERS | perm.DEAFEN_MEMBERS | perm.MOVE_MEMBERS | perm.MENTION_EVERYONE | perm.ADMIN

var obIDRE = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

func (a *App) registerOnboarding() {
	a.Hub.Register("onboarding.get", a.onboardingGet)
	a.Hub.Register("onboarding.set", a.onboardingSet)
	a.Hub.Register("onboarding.answer", a.onboardingAnswer)
}

func (a *App) obConfig() onboarding {
	var o onboarding
	if v := a.Store.Meta("onboarding"); v != "" {
		json.Unmarshal([]byte(v), &o)
	}
	if o.Questions == nil {
		o.Questions = []obQuestion{}
	}
	return o
}

func (a *App) obPicks(tok string) []string {
	var p []string
	if v := a.Store.Meta("onboarded:" + tok); v != "" {
		json.Unmarshal([]byte(v), &p)
	}
	return p
}

// obRoleSafe: the role exists, isn't @everyone and carries no moderation rights.
func (a *App) obRoleSafe(id int64) bool {
	r := a.findRole(id)
	return r != nil && r.ID != 0 && r.Perms&obUnsafe == 0
}

func (a *App) onboardingGet(s *hub.Session, d json.RawMessage) (any, error) {
	tok := ident.AccountToken(s.Key())
	v := a.Store.Meta("onboarded:" + tok)
	return map[string]any{"onboarding": a.obConfig(), "picks": a.obPicks(tok), "answered": v != ""}, nil
}

func (a *App) onboardingSet(s *hub.Session, d json.RawMessage) (any, error) {
	if err := a.need(s.Key(), 0, perm.MANAGE_SERVER); err != nil {
		return nil, err
	}
	var o onboarding
	if err := parse(d, &o); err != nil {
		return nil, err
	}
	bad := func(msg string) (any, error) { return nil, proto.Err("bad_request", msg) }
	o.Welcome = strings.TrimSpace(o.Welcome)
	if utf8.RuneCountInString(o.Welcome) > 500 {
		return bad("the welcome text is too long (500 characters at most)")
	}
	if len(o.Questions) > 5 {
		return bad("5 questions at most")
	}
	if o.Enabled && len(o.Questions) == 0 {
		return bad("add a question first")
	}
	ids := map[string]bool{}
	for i := range o.Questions {
		q := &o.Questions[i]
		q.Title = strings.TrimSpace(q.Title)
		if q.Title == "" || utf8.RuneCountInString(q.Title) > 100 || !obIDRE.MatchString(q.ID) || ids[q.ID] {
			return bad(fmt.Sprintf("question %d needs a title (100 characters at most)", i+1))
		}
		ids[q.ID] = true
		if len(q.Options) < 1 || len(q.Options) > 10 {
			return bad(fmt.Sprintf("question %d needs 1 to 10 answers", i+1))
		}
		for j := range q.Options {
			op := &q.Options[j]
			op.Label = strings.TrimSpace(op.Label)
			if op.Label == "" || utf8.RuneCountInString(op.Label) > 60 || !obIDRE.MatchString(op.ID) || ids[op.ID] {
				return bad(fmt.Sprintf("question %d, answer %d needs a label (60 characters at most)", i+1, j+1))
			}
			ids[op.ID] = true
			if op.RoleID != 0 && !a.obRoleSafe(op.RoleID) {
				return bad(fmt.Sprintf("the role for \"%s\" has moderation rights or is gone; answers can only give simple roles", op.Label))
			}
		}
	}
	b, _ := json.Marshal(o)
	a.Store.SetMeta("onboarding", string(b))
	a.Store.Audit(s.Key(), "onboarding.set", "", fmt.Sprintf("%d questions, enabled %v", len(o.Questions), o.Enabled))
	return map[string]any{"onboarding": o}, nil
}

func (a *App) onboardingAnswer(s *hub.Session, d json.RawMessage) (any, error) {
	var req struct {
		Picks []string `json:"picks"`
	}
	if err := parse(d, &req); err != nil {
		return nil, err
	}
	o := a.obConfig()
	if !o.Enabled {
		return nil, proto.Err("bad_request", "this server has no welcome questions")
	}
	tok := ident.AccountToken(s.Key())
	byID := map[string]obOption{}
	var picks []string
	for _, q := range o.Questions {
		n := 0
		for _, op := range q.Options {
			byID[op.ID] = op
			if slices.Contains(req.Picks, op.ID) {
				n++
				picks = append(picks, op.ID)
			}
		}
		if n > 1 && !q.Multi {
			return nil, proto.Err("bad_request", "pick one answer for: "+q.Title)
		}
	}
	if picks == nil {
		picks = []string{} // skipped: answered, nothing picked
	}
	want := map[int64]bool{}
	for _, id := range picks {
		if r := byID[id].RoleID; r != 0 && a.obRoleSafe(r) {
			want[r] = true
		}
	}
	// take back only roles that earlier picks gave (a moderator may have given the same role by hand)
	changed := false
	for _, id := range a.obPicks(tok) {
		if r := byID[id].RoleID; r != 0 && !want[r] {
			a.Store.AssignRole(s.Key(), r, false)
			changed = true
		}
	}
	have := a.Store.MemberRoles(s.Key())
	for r := range want {
		if !slices.Contains(have, r) {
			a.Store.AssignRole(s.Key(), r, true)
			changed = true
		}
	}
	b, _ := json.Marshal(picks)
	a.Store.SetMeta("onboarded:"+tok, string(b))
	if changed {
		a.pushStructure()
	}
	return map[string]any{"picks": picks}, nil
}
