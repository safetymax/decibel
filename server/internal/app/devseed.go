package app

import (
	"crypto/ed25519"
	"fmt"
	"math/rand"
	"time"

	"decibel/internal/perm"
	"decibel/internal/profile"
	"decibel/internal/store"
)

// SeedDev fills a fresh server with demo channels, roles, members (with signed
// profiles and effects) and 200 history messages. Runs once per database.
func (a *App) SeedDev() error {
	if a.Store.Meta("dev_seeded") == "1" {
		return nil
	}
	chs, _ := a.Store.Channels()
	var cat, vcat int64
	for _, c := range chs {
		if c.Kind == "category" && cat == 0 {
			cat = c.ID
		}
		if c.Kind == "voice" && c.ParentID != nil {
			vcat = *c.ParentID
		}
	}
	random, _ := a.Store.CreateChannel(store.Channel{Kind: "text", Name: "random", ParentID: &cat, Position: 2})
	a.Store.CreateChannel(store.Channel{Kind: "voice", Name: "Music room", ParentID: &vcat, Position: 2, BitrateKbps: 510, UserLimit: 4})
	ann, _ := a.Store.CreateChannel(store.Channel{Kind: "text", Name: "announcements", ParentID: &cat, Position: 0, SlowmodeSec: 30, Topic: "Server news"})
	a.Store.SetOverride(store.Override{ChannelID: ann, RoleID: 0, Deny: perm.SEND})
	mod, _ := a.Store.CreateRole("Moderator", "#7fd1ff", 5)
	a.Store.UpdateRole(store.Role{ID: mod, Name: "Moderator", Color: "#7fd1ff", Position: 5, Perms: perm.KICK | perm.BAN | perm.TIMEOUT | perm.MANAGE_MESSAGES | perm.VIEW_AUDIT})
	friends, _ := a.Store.CreateRole("Friends", "#ffb86b", 1)
	a.Store.UpdateRole(store.Role{ID: friends, Name: "Friends", Color: "#ffb86b", Position: 1})

	type fake struct {
		name, accent, status, effect string
	}
	fakes := []fake{
		{"Nova", "#b48cff", "building a base", `{"v":1,"duration_ms":6000,"loop":true,"trigger":"always","layers":[{"kind":"gradient","stops":[{"color":"#2b1055ff","at":0},{"color":"#7597deff","at":1000}],"angle":160},{"kind":"particles","shape":"star","color":"#ffffff","rate":6,"max":20,"life_ms":3000,"speed":120,"gravity":-60,"area":"card"}]}`},
		{"Kestrel", "#7fd1ff", "", `{"v":1,"duration_ms":4000,"loop":true,"trigger":"hover","layers":[{"kind":"frame","target":"avatar","color":"#7fd1ff","width":3,"style":"glow"},{"kind":"name","colors":["#7fd1ff","#c3f0ff"],"glow":500}]}`},
		{"Pebble", "#ffb86b", "afk", ""},
		{"Juniper", "#7dffb0", "mining", `{"v":1,"duration_ms":8000,"loop":true,"trigger":"always","layers":[{"kind":"gradient","stops":[{"color":"#0f2027ff","at":0},{"color":"#2c5364ff","at":1000}],"angle":200,"easing":"ease","keys":[{"at":0,"hue":0},{"at":500,"hue":40},{"at":1000,"hue":0}]}]}`},
	}
	keys := []ed25519.PrivateKey{}
	for i, f := range fakes {
		seed := make([]byte, 32)
		seed[0], seed[1] = 0xde, byte(i)
		k := ed25519.NewKeyFromSeed(seed)
		pub := k.Public().(ed25519.PublicKey)
		keys = append(keys, k)
		a.Store.AddMember(pub, false)
		if i < 2 {
			a.Store.AssignRole(pub, friends, true)
		}
		if i == 1 {
			a.Store.AssignRole(pub, mod, true)
		}
		eff := ""
		if f.effect != "" {
			eff = `"effect":` + f.effect + `,`
		}
		st := ""
		if f.status != "" {
			st = `,"status":"` + f.status + `"`
		}
		doc := fmt.Sprintf(`{"accent":"%s","bio":"Demo member %d.",%s"name":"%s","server_fp":"%s"%s,"updated_at":%d,"v":1}`,
			f.accent, i+1, eff, f.name, a.FP, st, time.Now().UnixMilli())
		if _, err := profile.Verify([]byte(doc), ed25519.Sign(k, append([]byte(profile.SigContext), doc...)), pub, a.FP); err != nil {
			return fmt.Errorf("dev profile %s: %w", f.name, err)
		}
		a.Store.SetProfile(pub, doc, ed25519.Sign(k, append([]byte(profile.SigContext), doc...)), time.Now().UnixMilli())
	}
	lines := []string{"anyone on tonight?", "the new farm is **huge**", "check `#random` for the screenshots", "lol", "brb",
		"> quoting the legend\nagreed", "who broke the nether portal again", "||spoiler: it was me||", "gg", "new map link soon",
		"can we raid the end city later?", "my internet is cooked", "I'm making tea, back in 5", "https://example.com/cool-thing"}
	general := int64(0)
	chs, _ = a.Store.Channels()
	for _, c := range chs {
		if c.Name == "general" {
			general = c.ID
		}
	}
	// A channel moved over from Discord (Server settings > From Discord shows lea and tom).
	if old, err := a.Store.CreateChannel(store.Channel{Kind: "text", Name: "old-discord", Position: 90}); err == nil {
		t0 := time.Date(2024, 2, 1, 20, 0, 0, 0, time.UTC).UnixMilli()
		for i, m := range []struct{ who, name, body string }{{"9", "lea", "raid tonight at 8?"}, {"9", "lea", "bring potions"}, {"4", "tom", "in!"}, {"9", "lea", "gg everyone"}} {
			a.Store.ImportMessage(old, store.ImportKey("discord:"+m.who), m.name, "discord", m.body, nil, t0+int64(i)*60000, nil)
		}
	}
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		ch := general
		if i%5 == 0 {
			ch = random
		}
		k := keys[r.Intn(len(keys))]
		a.Store.CreateMessage(ch, k.Public().(ed25519.PublicKey), lines[r.Intn(len(lines))], nil, nil)
	}
	return a.Store.SetMeta("dev_seeded", "1")
}
