package admin

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"decibel/internal/discordimport"
)

func TestDiscordImportPanel(t *testing.T) {
	e := newEnv(t)
	hits := 0
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bot good.tok.en" && strings.HasPrefix(r.URL.Path, "/api/") {
			w.WriteHeader(401)
			return
		}
		hits++
		switch r.URL.Path {
		case "/api/guilds/123456789012345678":
			w.Write([]byte(`{"id":"123456789012345678","name":"Raiders","roles":[{"id":"123456789012345678","name":"@everyone","permissions":"3263553"},{"id":"2","name":"Officer","position":1,"permissions":"8192"}],"emojis":[]}`))
		case "/api/guilds/123456789012345678/channels":
			w.Write([]byte(`[{"id":"10","type":4,"name":"Raid","position":0},{"id":"11","type":0,"name":"strats","position":0,"parent_id":"10"},{"id":"12","type":2,"name":"Raid Voice","position":1,"parent_id":"10"}]`))
		case "/api/channels/11/messages":
			if r.URL.Query().Get("after") == "0" {
				w.Write([]byte(`[{"id":"501","type":0,"content":"second","timestamp":"2024-02-01T10:00:01Z","author":{"id":"9","username":"lea"}},{"id":"500","type":0,"content":"first <@9>","timestamp":"2024-02-01T10:00:00Z","author":{"id":"9","username":"lea"},"mentions":[{"id":"9","username":"lea"}]}]`))
			} else {
				w.Write([]byte(`[]`))
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()
	e.p.DiscordAPI, e.p.DiscordCDN = fake.URL+"/api", fake.URL+"/cdn"
	c := e.signedIn()
	const g = "123456789012345678"

	if st, out := e.post(c, "/admin/api/discord/preview", map[string]any{"guild": "abc", "token": "x"}); st != 400 || !strings.Contains(out["error"].(string), "15 to 21 digits") {
		t.Fatalf("bad id: %d %v", st, out)
	}
	if st, out := e.post(c, "/admin/api/discord/preview", map[string]any{"guild": g, "token": "wrong"}); st != 502 || !strings.Contains(out["error"].(string), "didn't accept the token") {
		t.Fatalf("bad token: %d %v", st, out)
	}
	st, out := e.post(c, "/admin/api/discord/preview", map[string]any{"guild": g, "token": "Bot good.tok.en"})
	if st != 200 {
		t.Fatalf("preview %d %v", st, out)
	}
	plan := out["plan"].(map[string]any)
	if plan["guild"] != "Raiders" || len(plan["channels"].([]any)) != 3 || len(plan["roles"].([]any)) != 1 {
		t.Fatalf("plan %v", plan)
	}
	before, _ := e.a.Store.Channels()
	if st, out = e.post(c, "/admin/api/discord/apply", map[string]any{"guild": g, "token": "good.tok.en"}); st != 200 {
		t.Fatalf("apply %d %v", st, out)
	}
	after, _ := e.a.Store.Channels()
	if len(after)-len(before) != 3 {
		t.Fatalf("channels %d -> %d", len(before), len(after))
	}
	// A second run is refused unless asked for explicitly.
	if st, _ = e.post(c, "/admin/api/discord/apply", map[string]any{"guild": g, "token": "good.tok.en"}); st != 409 {
		t.Fatalf("second apply %d", st)
	}
	if st, out = e.post(c, "/admin/api/discord/preview", map[string]any{"guild": g, "token": "good.tok.en"}); out["done_before"] == "" {
		t.Fatalf("done_before missing %v", out)
	}
	// History for the server that came over before: matched through the remembered channel map.
	if st, out = e.post(c, "/admin/api/discord/apply", map[string]any{"guild": g, "token": "good.tok.en", "history": true}); st != 200 || out["job"] != true {
		t.Fatalf("history apply %d %v", st, out)
	}
	var job map[string]any
	for i := 0; i < 100; i++ {
		_, s := e.get(c, "/admin/api/discord/status")
		job, _ = s["job"].(map[string]any)
		if job != nil && job["running"] == false {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if job == nil || job["running"] != false || job["progress"].(map[string]any)["messages"].(float64) != 2 {
		t.Fatalf("job %v", job)
	}
	var strats int64
	chs, _ := e.a.Store.Channels()
	for _, ch := range chs {
		if ch.Name == "strats" {
			strats = ch.ID
		}
	}
	ms, _ := e.a.Store.History(strats, 1<<62, 10)
	if len(ms) != 2 || ms[len(ms)-1].Body != "first @lea" || ms[0].Origin != "discord" {
		t.Fatalf("messages %+v", ms)
	}
}

func TestDiscordBotLink(t *testing.T) {
	id := "1187654321098765432"
	tok := base64.RawStdEncoding.EncodeToString([]byte(id)) + ".abc.def"
	if got := discordimport.BotID(tok); got != id {
		t.Fatalf("BotID %q", got)
	}
	if discordimport.BotID("nonsense") != "" || discordimport.BotID("aGVsbG8.x.y") != "" {
		t.Fatal("non-tokens must give no id")
	}
	e := newEnv(t)
	c := e.signedIn()
	_, out := e.post(c, "/admin/api/discord/bot", map[string]any{"token": tok})
	if !strings.Contains(out["link"].(string), "client_id="+id) {
		t.Fatalf("link %v", out)
	}
}
