package discordimport

// Message history: copies the messages of the Discord channels that were brought over, oldest first,
// with their original time and the author's Discord name (no avatars), replies kept, files copied
// when asked. Only into Decibel channels that are still empty, so message ids stay in time order.
// Nobody is notified: an import is not news.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"decibel/internal/files"
	"decibel/internal/store"
)

type User struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Bot        bool   `json:"bot"`
}

func (u User) Name() string {
	if u.GlobalName != "" {
		return u.GlobalName
	}
	return u.Username
}

type DAttachment struct {
	URL         string `json:"url"`
	Filename    string `json:"filename"`
	Size        int64  `json:"size"`
	ContentType string `json:"content_type"`
}

type Message struct {
	ID          string        `json:"id"`
	Type        int           `json:"type"`
	Content     string        `json:"content"`
	Timestamp   time.Time     `json:"timestamp"`
	Author      User          `json:"author"`
	Mentions    []User        `json:"mentions"`
	Attachments []DAttachment `json:"attachments"`
	Stickers    []struct {
		Name string `json:"name"`
	} `json:"sticker_items"`
	Ref *struct {
		MessageID string `json:"message_id"`
	} `json:"message_reference"`
}

// HistoryOptions: Files also copies attachments (each up to MaxFile bytes; bigger ones become a note).
type HistoryOptions struct {
	Files   bool
	MaxFile int64
	// Origin key for authors' stand-in keys and the message origin (default "discord").
	By ed25519.PublicKey
}

// Progress is reported after every page and channel.
type Progress struct {
	Channel     string   `json:"channel"`
	ChannelsDone int     `json:"channels_done"`
	Channels    int      `json:"channels"`
	Messages    int      `json:"messages"`
	Files       int      `json:"files"`
	Notes       []string `json:"notes"`
	EmptyText   int      `json:"empty_text"`
}

// snowflake ids compare as numbers.
func idLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// Messages returns up to 100 messages after the id ("0" = from the start), oldest first. Waits and
// retries when Discord says to slow down.
func (c *Client) Messages(ctx context.Context, channelID, after string) ([]Message, error) {
	var ms []Message
	url := c.api() + "/channels/" + channelID + "/messages?limit=100&after=" + after
	for try := 0; ; try++ {
		err := c.get(ctx, url, true, &ms, nil)
		var rl *rateLimited
		if err != nil && asRate(err, &rl) && try < 8 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(rl.wait):
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		break
	}
	sort.Slice(ms, func(i, j int) bool { return idLess(ms[i].ID, ms[j].ID) })
	return ms, nil
}

func (c *Client) api() string {
	if c.API == "" {
		return "https://discord.com/api/v10"
	}
	return c.API
}

var (
	reUser    = regexp.MustCompile(`<@!?([0-9]+)>`)
	reRole    = regexp.MustCompile(`<@&([0-9]+)>`)
	reChannel = regexp.MustCompile(`<#([0-9]+)>`)
	reEmoji   = regexp.MustCompile(`<a?:([A-Za-z0-9_~]+):[0-9]+>`)
)

// Convert turns Discord's text into Decibel's: people and roles become plain @names (no pings),
// channels that came over become channel links, custom emoji become :name:.
func Convert(m Message, roles map[string]string, chMap map[string]int64, chNames map[string]string) string {
	names := map[string]string{}
	for _, u := range m.Mentions {
		names[u.ID] = u.Name()
	}
	s := reUser.ReplaceAllStringFunc(m.Content, func(t string) string {
		id := reUser.FindStringSubmatch(t)[1]
		if n, ok := names[id]; ok {
			return "@" + n
		}
		return "@someone"
	})
	s = reRole.ReplaceAllStringFunc(s, func(t string) string {
		if n, ok := roles[reRole.FindStringSubmatch(t)[1]]; ok {
			return "@" + n
		}
		return "@role"
	})
	s = reChannel.ReplaceAllStringFunc(s, func(t string) string {
		id := reChannel.FindStringSubmatch(t)[1]
		if d, ok := chMap[id]; ok {
			return "<#" + strconv.FormatInt(d, 10) + ">"
		}
		if n, ok := chNames[id]; ok {
			return "#" + n
		}
		return "#channel"
	})
	s = reEmoji.ReplaceAllStringFunc(s, func(t string) string { return ":" + emojiName(reEmoji.FindStringSubmatch(t)[1]) + ":" })
	// @everyone / @here stay plain words: an import never pings anyone.
	for _, st := range m.Stickers {
		s = strings.TrimSpace(s + "\n[sticker: " + st.Name + "]")
	}
	if r := []rune(s); len(r) > 4000 {
		s = string(r[:4000])
	}
	return s
}

// History copies every listed channel's messages. chMap: Discord channel id -> Decibel channel id
// (from Apply). Stops cleanly when ctx is cancelled (what's copied stays).
func (c *Client) History(ctx context.Context, st *store.Store, fl *files.Files, g *Guild, chs []Channel, chMap map[string]int64, o HistoryOptions, report func(Progress)) (Progress, error) {
	roles := map[string]string{}
	for _, r := range g.Roles {
		roles[r.ID] = r.Name
	}
	chNames := map[string]string{}
	var todo []Channel
	for _, ch := range sortedChannels(chs) {
		chNames[ch.ID] = ch.Name
		if k := kindOf(ch.Type); (k == "text") && chMap[ch.ID] != 0 {
			todo = append(todo, ch)
		}
	}
	p := Progress{Channels: len(todo)}
	for _, ch := range todo {
		p.Channel = ch.Name
		report(p)
		dst := chMap[ch.ID]
		if st.ChannelHasMessages(dst) {
			p.Notes = append(p.Notes, fmt.Sprintf("#%s already has messages here, left as it is", ch.Name))
			p.ChannelsDone++
			continue
		}
		idMap := map[string]int64{}
		after := "0"
		for {
			ms, err := c.Messages(ctx, ch.ID, after)
			if err != nil {
				if ctx.Err() != nil {
					return p, ctx.Err()
				}
				p.Notes = append(p.Notes, fmt.Sprintf("#%s: stopped: %v", ch.Name, err))
				break
			}
			if len(ms) == 0 {
				break
			}
			for _, m := range ms {
				after = m.ID
				if m.Type != 0 && m.Type != 19 { // only normal messages and replies (no join/pin notices)
					continue
				}
				body := Convert(m, roles, chMap, chNames)
				var atts []store.Attachment
				for _, a := range m.Attachments {
					if !o.Files {
						body = strings.TrimSpace(body + "\n" + a.Filename + " (file not copied)")
						continue
					}
					att, err := c.copyFile(ctx, fl, o, a)
					if err != nil {
						body = strings.TrimSpace(body + "\n" + a.Filename + " (" + err.Error() + ")")
						continue
					}
					atts = append(atts, att)
					p.Files++
				}
				if body == "" && len(atts) == 0 {
					if m.Content == "" && len(m.Attachments) == 0 && len(m.Stickers) == 0 {
						p.EmptyText++ // Discord hides the text from bots without the Message Content switch
					}
					continue
				}
				var reply *int64
				if m.Ref != nil {
					if id, ok := idMap[m.Ref.MessageID]; ok {
						reply = &id
					}
				}
				id, err := st.ImportMessage(dst, store.ImportKey("discord:"+m.Author.ID), m.Author.Name(), "discord", body, reply, m.Timestamp.UnixMilli(), atts)
				if err != nil {
					return p, fmt.Errorf("#%s: %w", ch.Name, err)
				}
				idMap[m.ID] = id
				p.Messages++
			}
			report(p)
			if len(ms) < 100 {
				break
			}
		}
		p.ChannelsDone++
		report(p)
	}
	p.Channel = ""
	return p, nil
}

func (c *Client) copyFile(ctx context.Context, fl *files.Files, o HistoryOptions, a DAttachment) (store.Attachment, error) {
	if o.MaxFile > 0 && a.Size > o.MaxFile {
		return store.Attachment{}, fmt.Errorf("too large to copy, %d MB", a.Size>>20)
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute}
	}
	res, err := hc.Do(req)
	if err != nil {
		return store.Attachment{}, fmt.Errorf("could not download it")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return store.Attachment{}, fmt.Errorf("Discord no longer has it")
	}
	limit := o.MaxFile
	if limit <= 0 {
		limit = 25 << 20
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return store.Attachment{}, fmt.Errorf("too large to copy")
	}
	f, err := fl.Put(o.By, bytes.NewReader(b), limit)
	if err != nil {
		return store.Attachment{}, fmt.Errorf("not stored: %v", err)
	}
	mime := a.ContentType
	if mime == "" {
		mime = f.Mime
	}
	if i := strings.IndexByte(mime, ';'); i > 0 {
		mime = mime[:i]
	}
	name := a.Filename
	if len(name) > 200 {
		name = name[:200]
	}
	return store.Attachment{Hash: f.Hash, Name: name, Mime: mime, Size: int64(len(b))}, nil
}

// rateLimited: Discord answered 429; wait this long.
type rateLimited struct{ wait time.Duration }

func (r *rateLimited) Error() string { return "rate limited" }

func asRate(err error, out **rateLimited) bool {
	r, ok := err.(*rateLimited)
	if ok {
		*out = r
	}
	return ok
}

// parse429 reads Discord's retry_after (seconds, may be fractional).
func parse429(b []byte) *rateLimited {
	var v struct {
		RetryAfter float64 `json:"retry_after"`
	}
	json.Unmarshal(b, &v)
	w := time.Duration(v.RetryAfter * float64(time.Second))
	if w <= 0 || w > time.Minute {
		w = 2 * time.Second
	}
	return &rateLimited{wait: w + 100*time.Millisecond}
}
