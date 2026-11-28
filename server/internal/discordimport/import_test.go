package discordimport

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"decibel/internal/files"
	"decibel/internal/perm"
	"decibel/internal/store"
)

const guildJSON = `{"id":"100","name":"Raiders","roles":[
 {"id":"100","name":"@everyone","position":0,"permissions":"` + "3263553" + `"},
 {"id":"201","name":"Officer","color":16711680,"position":2,"permissions":"8192"},
 {"id":"202","name":"Member","color":0,"position":1,"permissions":"0"},
 {"id":"203","name":"MEE6","position":3,"permissions":"8","managed":true}],
 "emojis":[{"id":"900","name":"PogChamp","animated":false}]}`

const channelsJSON = `[
 {"id":"1","type":4,"name":"Text","position":0},
 {"id":"2","type":0,"name":"general","topic":"hi","position":0,"parent_id":"1","rate_limit_per_user":5,
  "permission_overwrites":[{"id":"100","type":0,"allow":"0","deny":"2048"},{"id":"201","type":0,"allow":"2048","deny":"0"},{"id":"555","type":1,"allow":"8","deny":"0"}]},
 {"id":"3","type":2,"name":"Raid Voice","position":1,"parent_id":"1","user_limit":10,"bitrate":64000},
 {"id":"4","type":15,"name":"guides","position":2},
 {"id":"5","type":14,"name":"directory","position":3}]`

func TestImport(t *testing.T) {
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAHElEQVR42mP8z8Dwn4EIwDiqkL4KGRkZiVYIAKjFBgn3nVJZAAAAAElFTkSuQmCC")
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/guilds/100":
			auth = r.Header.Get("Authorization")
			w.Write([]byte(guildJSON))
		case "/api/guilds/100/channels":
			w.Write([]byte(channelsJSON))
		case "/cdn/emojis/900.png":
			w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	st, _ := store.Open(filepath.Join(dir, "d.db"))
	defer st.Close()
	fl := &files.Files{Dir: filepath.Join(dir, "files"), Store: st, Quota: func() int64 { return 1 << 30 }}
	c := &Client{Token: "tok", API: srv.URL + "/api", CDN: srv.URL + "/cdn"}
	g, chs, err := c.Fetch(context.Background(), "100")
	if err != nil || auth != "Bot tok" {
		t.Fatalf("fetch: %v (auth %q)", err, auth)
	}
	p := MakePlan(g, chs)
	if len(p.Roles) != 2 || p.Roles[0] != "Member" || len(p.Channels) != 4 || len(p.Skipped) != 1 {
		t.Fatalf("plan %+v", p)
	}
	pub, _, _ := ed25519.GenerateKey(nil)
	if _, err := c.Apply(context.Background(), st, fl, pub, g, chs, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	roles, _ := st.Roles()
	byName := map[string]store.Role{}
	for _, r := range roles {
		byName[r.Name] = r
	}
	off := byName["Officer"]
	if off.Color != "#ff0000" || off.Perms != perm.MANAGE_MESSAGES || off.Position <= byName["Member"].Position {
		t.Fatalf("officer %+v member %+v", off, byName["Member"])
	}
	if _, bot := byName["MEE6"]; bot {
		t.Fatal("bot-managed role copied")
	}
	for _, r := range roles {
		if r.ID == 0 && (r.Perms&perm.VIEW == 0 || r.Perms&perm.ADMIN != 0) {
			t.Fatalf("@everyone perms %b", r.Perms)
		}
	}
	got, _ := st.Channels()
	kinds := map[string]store.Channel{}
	for _, c := range got {
		kinds[c.Name] = c
	}
	gen, v, fo := kinds["general"], kinds["Raid Voice"], kinds["guides"]
	if gen.Kind != "text" || gen.ParentID == nil || *gen.ParentID != kinds["Text"].ID || gen.SlowmodeSec != 5 || gen.Topic != "hi" {
		t.Fatalf("general %+v", gen)
	}
	if v.Kind != "voice" || v.UserLimit != 10 || v.BitrateKbps != 64 || fo.Kind != "forum" {
		t.Fatalf("voice %+v forum %+v", v, fo)
	}
	if _, ok := kinds["directory"]; ok {
		t.Fatal("unsupported channel type copied")
	}
	ovs := st.Overrides(gen.ID)
	if len(ovs) != 2 {
		t.Fatalf("overrides %+v (member override must be skipped)", ovs)
	}
	for _, o := range ovs {
		if o.RoleID == 0 && o.Deny != perm.SEND || o.RoleID == off.ID && o.Allow != perm.SEND {
			t.Fatalf("override %+v", o)
		}
	}
	if !st.EmojiExists("pogchamp") {
		t.Fatal("emoji not imported")
	}
}
