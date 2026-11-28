package app

import (
	"testing"

	"decibel/internal/config"
)

func TestAutomodCheck(t *testing.T) {
	r := config.AutoMod{Words: []string{"badword", "free nitro"}, LinksNewMinutes: 10, MaxMentions: 2}
	now := int64(100 * 60_000)
	old, fresh := int64(1), now-60_000
	cases := []struct {
		body   string
		joined int64
		block  bool
	}{
		{"hello there", fresh, false},
		{"what a BadWord!", old, true},
		{"badwords are fine (not the whole word)", old, false},
		{"get FREE   nitro now", old, true},
		{"see https://example.com", fresh, true},
		{"see https://example.com", old, false},
		{"join discord.gg/abc", fresh, true},
		{"<@db1-aaa> <@db1-bbb>", old, false},
		{"<@db1-aaa> <@db1-bbb> <@db1-ccc>", old, true},
		{"<@db1-aaa> <@db1-aaa> <@db1-aaa>", old, false},
	}
	for _, c := range cases {
		if got := automodCheck(r, c.body, c.joined, now) != ""; got != c.block {
			t.Errorf("%q joined %d: blocked=%v, want %v", c.body, c.joined, got, c.block)
		}
	}
	if automodCheck(config.AutoMod{}, "badword https://x.com <@db1-a> <@db1-b>", now, now) != "" {
		t.Error("empty rules must allow everything")
	}
}

func TestAutomodOnSend(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	c := e.app.C()
	next := *c
	next.AutoMod = config.AutoMod{Words: []string{"badword"}}
	e.app.cfg.Store(&next)
	m := e.join(5)
	_, er := m.Request("msg.send", map[string]any{"channel_id": ch, "body": "you badword"})
	wantErr(t, er, "automod")
	mustT(t)(m.Request("msg.send", map[string]any{"channel_id": ch, "body": "you are great"}))
	// Moderators (the owner) are not filtered.
	mustT(t)(e.owner.Request("msg.send", map[string]any{"channel_id": ch, "body": "quoting: badword"}))
}
