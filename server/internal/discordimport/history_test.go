package discordimport

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"decibel/internal/files"
	"decibel/internal/ident"
	"decibel/internal/store"
)

func TestConvert(t *testing.T) {
	m := Message{Content: "hi <@1> and <@!2>, see <#10> and <#99>, <@&5> <:Pog:7> <a:Dance:8> @everyone", Mentions: []User{{ID: "1", Username: "anna"}, {ID: "2", Username: "b", GlobalName: "Ben"}}}
	got := Convert(m, map[string]string{"5": "Officer"}, map[string]int64{"10": 42}, map[string]string{"99": "voice-only"})
	want := "hi @anna and @Ben, see <#42> and #voice-only, @Officer :pog: :dance: @everyone"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestHistory(t *testing.T) {
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAYAAADED76LAAAAHElEQVR42mP8z8Dwn4EIwDiqkL4KGRkZiVYIAKjFBgn3nVJZAAAAAElFTkSuQmCC")
	// 150 messages in #general: two pages; the first request is rate limited once.
	limited := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/channels/2/messages":
			if !limited {
				limited = true
				w.WriteHeader(429)
				w.Write([]byte(`{"retry_after":0.05}`))
				return
			}
			after := r.URL.Query().Get("after")
			start := 1
			if after != "0" {
				fmt.Sscan(after, &start)
				start++
			}
			var parts []string
			for i := start + 99; i >= start; i-- { // newest first, like Discord
				if i > 150 {
					continue
				}
				extra := ""
				switch i {
				case 1:
					extra = `,"attachments":[{"url":"` + srv.URL + `/cdn/a.png","filename":"a.png","size":100,"content_type":"image/png"}]`
				case 2:
					extra = `,"type":19,"message_reference":{"message_id":"1"}`
				case 3:
					extra = `,"attachments":[{"url":"` + srv.URL + `/cdn/big.bin","filename":"big.bin","size":999999999}]`
				case 4:
					extra = `,"type":7` // "joined the server" notice: skipped
				}
				parts = append(parts, fmt.Sprintf(`{"id":"%d","type":0,"content":"msg %d","timestamp":"2024-01-01T00:%02d:%02dZ","author":{"id":"77","username":"anna"}%s}`, i, i, i/60, i%60, extra))
			}
			w.Write([]byte("[" + strings.Join(parts, ",") + "]"))
		case r.URL.Path == "/cdn/a.png":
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
	pub, _, _ := ed25519.GenerateKey(nil)
	gen, _ := st.CreateChannel(store.Channel{Kind: "text", Name: "general"})
	full, _ := st.CreateChannel(store.Channel{Kind: "text", Name: "busy"})
	st.CreateMessage(full, pub, "already here", nil, nil)
	c := &Client{Token: "tok", API: srv.URL + "/api"}
	g := &Guild{ID: "100", Name: "Raiders"}
	chs := []Channel{{ID: "2", Type: 0, Name: "general"}, {ID: "3", Type: 0, Name: "busy"}}
	reports := 0
	pr, err := c.History(context.Background(), st, fl, g, chs, map[string]int64{"2": gen, "3": full}, HistoryOptions{Files: true, MaxFile: 1 << 20, By: pub}, func(Progress) { reports++ })
	if err != nil {
		t.Fatal(err)
	}
	if pr.Messages != 149 || pr.Files != 1 || pr.ChannelsDone != 2 || reports < 3 || !limited {
		t.Fatalf("progress %+v reports %d", pr, reports)
	}
	if len(pr.Notes) != 1 || !strings.Contains(pr.Notes[0], "#busy already has messages") {
		t.Fatalf("notes %v", pr.Notes)
	}
	ms, _ := st.History(gen, 1<<62, 200)
	if len(ms) != 149 {
		t.Fatalf("stored %d", len(ms))
	}
	byBody := map[string]*store.Message{}
	for _, m := range ms {
		byBody[strings.SplitN(m.Body, "\n", 2)[0]] = m
		if m.Webhook != "anna" || m.Origin != "discord" || m.Author != ident.AccountToken(store.ImportKey("discord:77")) {
			t.Fatalf("author/origin %+v", m)
		}
	}
	m1, m2, m3 := byBody["msg 1"], byBody["msg 2"], byBody["msg 3"]
	if len(m1.Attachments) != 1 || m1.Attachments[0].Mime != "image/png" {
		t.Fatalf("attachment %+v", m1.Attachments)
	}
	if m2.ReplyTo == nil || *m2.ReplyTo != m1.ID {
		t.Fatalf("reply %+v", m2)
	}
	if !strings.Contains(m3.Body, "big.bin (too large to copy") {
		t.Fatalf("big file note %q", m3.Body)
	}
	if m1.CreatedAt != 1704067201000 || m1.ID > m2.ID {
		t.Fatalf("time/order %d %d %d", m1.CreatedAt, m1.ID, m2.ID)
	}
}
