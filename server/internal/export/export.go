// Package export writes a server's chat history to plain files the host can keep or move:
// one JSON file per channel (messages with threads, reactions, attachments by name) and one
// self-contained HTML page to read it in any browser. Nothing leaves the host's computer.
package export

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"time"

	"decibel/internal/store"
)

type Msg struct {
	ID          int64              `json:"id"`
	Author      string             `json:"author"`
	Name        string             `json:"name"`
	Body        string             `json:"body"`
	At          string             `json:"at"`
	Edited      string             `json:"edited,omitempty"`
	ReplyTo     *int64             `json:"reply_to,omitempty"`
	Webhook     string             `json:"webhook,omitempty"`
	Attachments []store.Attachment `json:"attachments,omitempty"`
	Reactions   []store.Reaction   `json:"reactions,omitempty"`
	Thread      []Msg              `json:"thread,omitempty"`
}

type Channel struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Topic    string `json:"topic,omitempty"`
	Messages []Msg  `json:"messages"`
}

// Run exports every text and voice channel into dir and returns how many messages it wrote.
func Run(st *store.Store, serverName, dir string) (int, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	names := map[string]string{}
	if ms, err := st.Members(); err == nil {
		for _, m := range ms {
			var p struct{ Name string }
			json.Unmarshal([]byte(m.Profile), &p)
			names[m.Token] = p.Name
		}
	}
	conv := func(m *store.Message) Msg {
		out := Msg{ID: m.ID, Author: m.Author, Name: names[m.Author], Body: m.Body, At: ts(m.CreatedAt), ReplyTo: m.ReplyTo, Webhook: m.Webhook,
			Attachments: m.Attachments, Reactions: m.Reactions}
		if m.EditedAt > 0 {
			out.Edited = ts(m.EditedAt)
		}
		if m.Webhook != "" {
			out.Name = m.Webhook
		}
		return out
	}
	all := func(page func(before int64) ([]*store.Message, error)) ([]*store.Message, error) {
		var out []*store.Message
		var before int64
		for {
			ms, err := page(before)
			if err != nil {
				return nil, err
			}
			out = append(out, ms...)
			if len(ms) < 100 {
				break
			}
			before = ms[len(ms)-1].ID
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out, nil
	}
	chs, err := st.Channels()
	if err != nil {
		return 0, err
	}
	var exported []Channel
	total := 0
	for _, c := range chs {
		if c.Kind != "text" && c.Kind != "voice" && c.Kind != "forum" {
			continue
		}
		ms, err := all(func(b int64) ([]*store.Message, error) { return st.History(c.ID, b, 100) })
		if err != nil {
			return total, err
		}
		ch := Channel{ID: c.ID, Name: c.Name, Kind: c.Kind, Topic: c.Topic, Messages: []Msg{}}
		for _, m := range ms {
			x := conv(m)
			if m.Thread != nil {
				rs, err := all(func(b int64) ([]*store.Message, error) { return st.ThreadHistory(m.ID, b, 100) })
				if err != nil {
					return total, err
				}
				for _, r := range rs {
					x.Thread = append(x.Thread, conv(r))
				}
				total += len(rs)
			}
			ch.Messages = append(ch.Messages, x)
		}
		if c.Kind == "voice" && len(ch.Messages) == 0 {
			continue
		}
		total += len(ms)
		b, _ := json.MarshalIndent(ch, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("channel-%d-%s.json", c.ID, safe(c.Name))), b, 0o600); err != nil {
			return total, err
		}
		exported = append(exported, ch)
	}
	f, err := os.OpenFile(filepath.Join(dir, "index.html"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return total, err
	}
	defer f.Close()
	return total, page.Execute(f, map[string]any{"Server": serverName, "When": time.Now().Format("2 January 2006, 15:04"), "Channels": exported})
}

func ts(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }

func safe(s string) string {
	out := []rune{}
	for _, r := range s {
		if r == '/' || r == '\\' || r == '.' || r < 32 {
			r = '_'
		}
		out = append(out, r)
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return string(out)
}

var page = template.Must(template.New("x").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Server}} archive</title><style>
body{font:15px/1.5 system-ui,sans-serif;max-width:860px;margin:0 auto;padding:24px 16px;color:#221d2c;background:#faf8fd}
@media (prefers-color-scheme:dark){body{color:#ece8f4;background:#15131c}.m,.t{border-color:#322d3e!important}.f{color:#a59fb4!important}}
h1{margin:0 0 4px}h2{margin:32px 0 8px;border-bottom:2px solid #c2185b;padding-bottom:4px}.f{color:#6b6478;font-size:.85rem}
.m{padding:6px 0;border-bottom:1px solid #e2dcec}.m b{margin-right:8px}.body{white-space:pre-wrap;overflow-wrap:anywhere}
.t{margin:6px 0 4px 20px;padding-left:12px;border-left:3px solid #e2dcec}nav a{margin-right:12px}
</style></head><body><h1>{{.Server}}</h1><p class="f">Exported {{.When}} from the server. Files are listed by name; the host keeps them on the server.</p>
<nav>{{range .Channels}}<a href="#c{{.ID}}">#{{.Name}}</a>{{end}}</nav>
{{range .Channels}}<h2 id="c{{.ID}}">#{{.Name}}</h2>{{if .Topic}}<p class="f">{{.Topic}}</p>{{end}}
{{range .Messages}}<div class="m"><b>{{if .Name}}{{.Name}}{{else}}{{.Author}}{{end}}</b><span class="f">{{.At}}{{if .Edited}} (edited){{end}}</span>
<div class="body">{{.Body}}</div>{{range .Attachments}}<div class="f">File: {{.Name}}</div>{{end}}
{{if .Thread}}<div class="t">{{range .Thread}}<div class="m"><b>{{if .Name}}{{.Name}}{{else}}{{.Author}}{{end}}</b><span class="f">{{.At}}</span><div class="body">{{.Body}}</div></div>{{end}}</div>{{end}}
</div>{{else}}<p class="f">No messages.</p>{{end}}{{end}}
</body></html>`))
