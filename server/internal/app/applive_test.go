package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAppViewersSignalsAndLog(t *testing.T) {
	e := newEnv(t)
	installApp(t, e, "board", `{"id":"board","name":"Board","contexts":["channel","voice"],"live":true,"log":{"max_entries":3}}`)
	ch := appChannelFor(t, e, "board")
	b := e.join(2)
	// a signal needs the app open
	_, er := b.Request("app.signal", map[string]any{"channel_id": ch, "data": map[string]any{"x": 1}})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("app.open", map[string]any{"channel_id": ch}))
	var v struct{ Viewers []string }
	json.Unmarshal(mustT(t)(b.Request("app.open", map[string]any{"channel_id": ch})), &v)
	if len(v.Viewers) != 2 {
		t.Fatalf("viewers %v", v.Viewers)
	}
	mustT(t)(b.Request("app.signal", map[string]any{"channel_id": ch, "data": map[string]any{"pt": []int{1, 2}}}))
	if d, ok := e.owner.Next("app.signal", 2*time.Second); !ok || !strings.Contains(string(d), `"pt":[1,2]`) || !strings.Contains(string(d), tok(b)) {
		t.Fatalf("no signal: %s", d)
	}
	_, er = b.Request("app.signal", map[string]any{"channel_id": ch, "data": strings.Repeat("x", 5000)})
	wantErr(t, er, "too_large")
	// log: add, list, remove own, others can't remove, full, clear needs a moderator
	var add struct{ ID int64 }
	json.Unmarshal(mustT(t)(b.Request("app.log.add", map[string]any{"channel_id": ch, "entry": map[string]any{"t": "stroke"}})), &add)
	if d, ok := e.owner.Next("app.log", 2*time.Second); !ok || !strings.Contains(string(d), `"t":"stroke"`) {
		t.Fatalf("no log event: %s", d)
	}
	mustT(t)(e.owner.Request("app.log.add", map[string]any{"channel_id": ch, "entry": map[string]any{"t": "note"}}))
	mustT(t)(e.owner.Request("app.log.add", map[string]any{"channel_id": ch, "entry": map[string]any{"t": "note2"}}))
	_, er = b.Request("app.log.add", map[string]any{"channel_id": ch, "entry": map[string]any{"t": "x"}})
	wantErr(t, er, "full")
	var list struct {
		Entries []struct {
			ID int64
			By string
		}
	}
	json.Unmarshal(mustT(t)(b.Request("app.log.list", map[string]any{"channel_id": ch})), &list)
	if len(list.Entries) != 3 || list.Entries[0].By != tok(b) {
		t.Fatalf("list %+v", list)
	}
	_, er = b.Request("app.log.remove", map[string]any{"channel_id": ch, "id": list.Entries[1].ID})
	wantErr(t, er, "forbidden")
	mustT(t)(b.Request("app.log.remove", map[string]any{"channel_id": ch, "id": add.ID}))
	_, er = b.Request("app.log.clear", map[string]any{"channel_id": ch})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("app.log.clear", map[string]any{"channel_id": ch}))
	json.Unmarshal(mustT(t)(b.Request("app.log.list", map[string]any{"channel_id": ch})), &list)
	if len(list.Entries) != 0 {
		t.Fatalf("not cleared %+v", list)
	}
	// closing drops the viewer
	b.Close()
	time.Sleep(200 * time.Millisecond)
	live.mu.Lock()
	n := 0
	for _, vs := range live.viewers {
		n += len(vs)
	}
	live.mu.Unlock()
	if n != 1 {
		t.Fatalf("viewers after close: %d", n)
	}
}

// Log ids never repeat, even after everything was removed (clients skip ids they have seen).
func TestAppLogIDsNeverRepeat(t *testing.T) {
	e := newEnv(t)
	installApp(t, e, "board", `{"id":"board","name":"Board","live":true,"log":{}}`)
	ch := appChannelFor(t, e, "board")
	var a struct{ ID int64 }
	json.Unmarshal(mustT(t)(e.owner.Request("app.log.add", map[string]any{"channel_id": ch, "entry": map[string]any{"n": 1}})), &a)
	mustT(t)(e.owner.Request("app.log.remove", map[string]any{"channel_id": ch, "id": a.ID}))
	var b struct{ ID int64 }
	json.Unmarshal(mustT(t)(e.owner.Request("app.log.add", map[string]any{"channel_id": ch, "entry": map[string]any{"n": 2}})), &b)
	if b.ID <= a.ID {
		t.Fatalf("id reused: %d after %d", b.ID, a.ID)
	}
}
