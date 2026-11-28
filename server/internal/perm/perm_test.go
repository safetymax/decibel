package perm

import "testing"

func TestEffective(t *testing.T) {
	everyone := Role{ID: 0, Perms: VIEW | SEND}
	mods := Role{ID: 5, Perms: KICK}
	muted := Role{ID: 6}
	cases := []struct {
		name      string
		owner     bool
		roles     []Role
		overrides []Override
		want      func(uint64) bool
	}{
		{"owner gets all", true, []Role{everyone}, nil, func(p uint64) bool { return p == All }},
		{"admin gets all", false, []Role{everyone, {ID: 2, Perms: ADMIN}}, []Override{{RoleID: 0, Deny: VIEW}}, func(p uint64) bool { return p == All }},
		{"base roles or", false, []Role{everyone, mods}, nil, func(p uint64) bool { return p == VIEW|SEND|KICK }},
		{"everyone deny send, role allow send -> allowed", false, []Role{everyone, mods},
			[]Override{{RoleID: 0, Deny: SEND}, {RoleID: 5, Allow: SEND}}, func(p uint64) bool { return p&SEND != 0 }},
		{"role deny + other role allow -> allowed", false, []Role{everyone, mods, muted},
			[]Override{{RoleID: 6, Deny: SEND}, {RoleID: 5, Allow: SEND}}, func(p uint64) bool { return p&SEND != 0 }},
		{"role deny alone -> denied", false, []Role{everyone, muted},
			[]Override{{RoleID: 6, Deny: SEND}}, func(p uint64) bool { return p&SEND == 0 && p&VIEW != 0 }},
		{"everyone deny view hides", false, []Role{everyone}, []Override{{RoleID: 0, Deny: VIEW}}, func(p uint64) bool { return p&VIEW == 0 }},
		{"override for role not held ignored", false, []Role{everyone}, []Override{{RoleID: 5, Allow: KICK}}, func(p uint64) bool { return p&KICK == 0 }},
	}
	for _, c := range cases {
		if got := Effective(c.owner, c.roles, c.overrides); !c.want(got) {
			t.Errorf("%s: got %b", c.name, got)
		}
	}
}

func TestHighest(t *testing.T) {
	if Highest([]Role{{ID: 0, Position: 0}, {ID: 3, Position: 7}, {ID: 4, Position: 2}}) != 7 {
		t.Fatal("highest wrong")
	}
}
