package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func hookPost(t *testing.T, e *env, path, body string) (int, map[string]any) {
	res, err := http.Post(e.srv.URL+path, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestWebhookDiscordCompatible(t *testing.T) {
	e := newEnv(t)
	var w struct{ Channels []struct{ ID int64; Kind string } }
	json.Unmarshal(e.owner.Welcome, &w)
	var ch int64
	for _, c := range w.Channels {
		if c.Kind == "text" {
			ch = c.ID
			break
		}
	}
	cr, er := e.owner.Request("webhook.create", map[string]any{"channel_id": ch, "name": "GitHub"})
	if er != nil {
		t.Fatal(er)
	}
	var hook struct{ ID, Token, Path string }
	json.Unmarshal(cr, &hook)

	// Plain content, Discord style: 204.
	st, _ := hookPost(t, e, hook.Path, `{"content":"build passed","avatar_url":"https://example.com/a.png"}`)
	if st != 204 {
		t.Fatalf("status %d", st)
	}
	ev, ok := e.owner.Next("msg.new", 2*time.Second)
	if !ok || !strings.Contains(string(ev), `"webhook":"GitHub"`) || !strings.Contains(string(ev), "build passed") {
		t.Fatalf("no webhook message: %s", ev)
	}
	// Embeds + username override + wait=true returns the message.
	st, m := hookPost(t, e, hook.Path+"?wait=true", `{"username":"CI bot","embeds":[{"title":"Release 1.2","url":"https://x.test/r","description":"All green","fields":[{"name":"Tests","value":"412 passed"}],"footer":{"text":"main"}}]}`)
	if st != 200 || m["webhook"] != "CI bot" || !strings.Contains(m["body"].(string), "**Release 1.2**") || !strings.Contains(m["body"].(string), "**Tests:** 412 passed") {
		t.Fatalf("embed post: %d %v", st, m)
	}
	// Wrong token: 404 like Discord.
	if st, out := hookPost(t, e, "/api/webhooks/"+hook.ID+"/AAAA", `{"content":"x"}`); st != 404 || out["code"].(float64) != 10015 {
		t.Fatalf("wrong token: %d %v", st, out)
	}
	// Empty: 400.
	if st, _ := hookPost(t, e, hook.Path, `{"content":"  "}`); st != 400 {
		t.Fatalf("empty: %d", st)
	}
	// Listed without the token; deleting it stops posting.
	lr, _ := e.owner.Request("webhook.list", nil)
	if !strings.Contains(string(lr), hook.ID) || strings.Contains(string(lr), hook.Token) {
		t.Fatalf("list: %s", lr)
	}
	e.owner.Request("webhook.delete", map[string]any{"id": hook.ID})
	if st, _ := hookPost(t, e, hook.Path, `{"content":"x"}`); st != 404 {
		t.Fatalf("after delete: %d", st)
	}
}

func TestGitHubWebhook(t *testing.T) {
	e := newEnv(t)
	var w struct{ Channels []struct{ ID int64; Kind string } }
	json.Unmarshal(e.owner.Welcome, &w)
	var ch int64
	for _, c := range w.Channels {
		if c.Kind == "text" {
			ch = c.ID
			break
		}
	}
	cr, _ := e.owner.Request("webhook.create", map[string]any{"channel_id": ch, "name": "Repo"})
	var hook struct{ Path string }
	json.Unmarshal(cr, &hook)
	send := func(event, ctype, body string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+hook.Path+"/github", strings.NewReader(body))
		req.Header.Set("Content-Type", ctype)
		req.Header.Set("X-GitHub-Event", event)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if st := send("ping", "application/json", `{"zen":"hi","repository":{"full_name":"a/b"}}`); st != 204 {
		t.Fatalf("ping %d", st)
	}
	push := `{"ref":"refs/heads/main","compare":"https://github.com/a/b/compare/x","repository":{"full_name":"a/b"},"sender":{"login":"max"},"commits":[{"id":"0123456789abcdef","message":"fix voice\n\ndetails","author":{"name":"Max"}}]}`
	if st := send("push", "application/json", push); st != 204 {
		t.Fatalf("push %d", st)
	}
	ev, ok := e.owner.Next("msg.new", 2*time.Second)
	if !ok || !strings.Contains(string(ev), "pushed 1 commit to `main` in a/b") || !strings.Contains(string(ev), "`0123456` fix voice") || !strings.Contains(string(ev), `"webhook":"GitHub"`) {
		t.Fatalf("push message: %s", ev)
	}
	form := "payload=" + url.QueryEscape(`{"action":"published","repository":{"full_name":"a/b"},"release":{"tag_name":"v1","name":"One","html_url":"https://x/r","body":"notes"}}`)
	if st := send("release", "application/x-www-form-urlencoded", form); st != 204 {
		t.Fatalf("release %d", st)
	}
	ev, ok = e.owner.Next("msg.new", 2*time.Second)
	if !ok || !strings.Contains(string(ev), "New release in a/b: One") {
		t.Fatalf("release message: %s", ev)
	}
	// Uninteresting actions are skipped quietly.
	if st := send("issues", "application/json", `{"action":"labeled","issue":{"number":1,"title":"x"},"repository":{"full_name":"a/b"}}`); st != 204 {
		t.Fatalf("labeled %d", st)
	}
	if _, ok := e.owner.Next("msg.new", 300*time.Millisecond); ok {
		t.Fatal("labeled event posted a message")
	}
}
