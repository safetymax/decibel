package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func installApp(t *testing.T, e *env, id, manifest string) {
	dir := filepath.Join(e.app.C().Server.DataDir, "apps", id)
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appChannelFor(t *testing.T, e *env, app string) int64 {
	var out struct{ Channel struct{ ID int64 } }
	json.Unmarshal(mustT(t)(e.owner.Request("channel.create", map[string]any{"kind": "app", "name": app, "app": app})), &out)
	return out.Channel.ID
}

type stateResp struct {
	State map[string]any
	Rev   int64
	At    int64
	Now   int64
}

func TestAppStateSetGetConflictAndPush(t *testing.T) {
	e := newEnv(t)
	installApp(t, e, "watch", `{"id":"watch","name":"Watch","contexts":["channel","voice"],"embeds":["youtube"],"state":{"max_bytes":200}}`)
	ch := appChannelFor(t, e, "watch")
	b := e.join(2)

	var st stateResp
	json.Unmarshal(mustT(t)(b.Request("app.state.get", map[string]any{"channel_id": ch})), &st)
	if st.Rev != 0 || len(st.State) != 0 || st.Now == 0 {
		t.Fatalf("fresh state %+v", st)
	}
	json.Unmarshal(mustT(t)(e.owner.Request("app.state.set", map[string]any{"channel_id": ch, "rev": 0, "patch": map[string]any{"cur": map[string]any{"id": "abc", "playing": true}, "queue": []string{"x"}}})), &st)
	if st.Rev != 1 {
		t.Fatalf("rev %d", st.Rev)
	}
	// merge: nested object merges, null deletes
	st = stateResp{}
	json.Unmarshal(mustT(t)(b.Request("app.state.set", map[string]any{"channel_id": ch, "patch": map[string]any{"cur": map[string]any{"playing": false}, "queue": nil}})), &st)
	cur, _ := st.State["cur"].(map[string]any)
	if st.Rev != 2 || cur["id"] != "abc" || cur["playing"] != false || st.State["queue"] != nil {
		t.Fatalf("merge %+v", st)
	}
	// the other viewer got pushes
	if p, ok := e.owner.Next("app.state", 2*time.Second); !ok || !strings.Contains(string(p), `"rev":2`) && !strings.Contains(string(p), `"rev":1`) {
		t.Fatalf("no app.state push: %s", p)
	}
	// stale rev
	_, er := b.Request("app.state.set", map[string]any{"channel_id": ch, "rev": 1, "patch": map[string]any{"x": 1}})
	wantErr(t, er, "conflict")
	// too large
	_, er = b.Request("app.state.set", map[string]any{"channel_id": ch, "patch": map[string]any{"big": strings.Repeat("a", 300)}})
	wantErr(t, er, "bad_request") // the patch alone is over the cap
	_, er = b.Request("app.state.set", map[string]any{"channel_id": ch, "patch": map[string]any{"a": strings.Repeat("a", 90), "b": strings.Repeat("b", 90)}})
	wantErr(t, er, "too_large")
	// not an object
	_, er = b.Request("app.state.set", map[string]any{"channel_id": ch, "patch": []int{1}})
	wantErr(t, er, "bad_request")
	// survives a reload (saved for app channels)
	e.app.appMu.Lock()
	e.app.appStates = nil
	e.app.appMu.Unlock()
	json.Unmarshal(mustT(t)(b.Request("app.state.get", map[string]any{"channel_id": ch})), &st)
	if st.Rev != 2 {
		t.Fatalf("not saved: %+v", st)
	}
}

func TestAppStateNeedsStateAndView(t *testing.T) {
	e := newEnv(t)
	installApp(t, e, "plain", `{"id":"plain","name":"Plain"}`)
	ch := appChannelFor(t, e, "plain")
	_, er := e.owner.Request("app.state.get", map[string]any{"channel_id": ch})
	wantErr(t, er, "forbidden")
	_, er = e.owner.Request("app.state.get", map[string]any{"channel_id": e.firstChannel()})
	wantErr(t, er, "not_found")
}

func TestAppStateRateLimit(t *testing.T) {
	e := newEnv(t)
	installApp(t, e, "watch", `{"id":"watch","name":"Watch","state":{}}`)
	ch := appChannelFor(t, e, "watch")
	var last error
	for i := 0; i < stateBurst+1; i++ {
		if _, er := e.owner.Request("app.state.set", map[string]any{"channel_id": ch, "patch": map[string]any{"n": i}}); er != nil {
			last = er
		}
	}
	if last == nil || !strings.Contains(last.Error(), "rate_limited") {
		t.Fatalf("no rate limit: %v", last)
	}
}

func TestVoiceActivity(t *testing.T) {
	e, ch := voiceEnv(t)
	installApp(t, e, "watch", `{"id":"watch","name":"Watch Together","contexts":["channel","voice"],"state":{}}`)
	installApp(t, e, "devnews", `{"id":"devnews","name":"Dev News"}`)
	b := e.join(2)
	// not in the room
	_, er := b.Request("voice.activity.start", map[string]any{"channel_id": ch, "app": "watch"})
	wantErr(t, er, "forbidden")
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	_, er = b.Request("voice.activity.start", map[string]any{"channel_id": ch, "app": "devnews"})
	wantErr(t, er, "not_found") // channel-only app
	var list struct{ Apps []struct{ ID string } }
	json.Unmarshal(mustT(t)(b.Request("apps.activities", nil)), &list)
	ids := map[string]bool{}
	for _, x := range list.Apps {
		ids[x.ID] = true
	}
	if !ids["watch"] || ids["devnews"] {
		t.Fatalf("activities %+v", list)
	}
	mustT(t)(b.Request("voice.activity.start", map[string]any{"channel_id": ch, "app": "watch"}))
	deadline := time.Now().Add(2 * time.Second)
	for {
		u, ok := e.owner.Next("voice.update", time.Until(deadline))
		if !ok {
			t.Fatal("no voice.update with the activity")
		}
		if strings.Contains(string(u), `"app":"watch"`) {
			break
		}
	}
	// state for the activity: only people in the room
	mustT(t)(b.Request("app.state.set", map[string]any{"channel_id": ch, "voice": true, "patch": map[string]any{"v": 1}}))
	_, er = e.owner.Request("app.state.get", map[string]any{"channel_id": ch, "voice": true})
	wantErr(t, er, "forbidden")
	// a new member sees it in the welcome
	c := e.join(3)
	if !strings.Contains(string(c.Welcome), `"voice_activities":{"`) {
		t.Fatalf("welcome lacks the activity")
	}
	// restart = fresh state
	mustT(t)(b.Request("voice.activity.start", map[string]any{"channel_id": ch, "app": "watch"}))
	var st stateResp
	json.Unmarshal(mustT(t)(b.Request("app.state.get", map[string]any{"channel_id": ch, "voice": true})), &st)
	if st.Rev != 0 {
		t.Fatalf("restart kept state %+v", st)
	}
	// the room empties -> activity ends
	mustT(t)(b.Request("voice.leave", nil))
	time.Sleep(200 * time.Millisecond)
	if e.app.voiceActivity(ch) != nil {
		t.Fatal("activity outlived the room")
	}
}
