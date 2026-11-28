package preview

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var ytID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// YouTubeID returns the video id of a YouTube link (watch?v=, youtu.be/, shorts/, embed/, live/), or "".
func YouTubeID(u *url.URL) string {
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	host = strings.TrimPrefix(host, "m.")
	var id string
	switch host {
	case "youtu.be":
		id = strings.Trim(u.Path, "/")
	case "youtube.com", "music.youtube.com", "youtube-nocookie.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		} else {
			for _, pre := range []string{"/shorts/", "/embed/", "/live/", "/v/"} {
				if strings.HasPrefix(u.Path, pre) {
					id = strings.SplitN(strings.TrimPrefix(u.Path, pre), "/", 2)[0]
				}
			}
		}
	}
	if !ytID.MatchString(id) {
		return ""
	}
	return id
}

// YouTube pages often show a consent page to servers; oEmbed answers reliably with the title,
// channel and thumbnail. The client gets `video` so it can offer to play it (only after a click).
var oembedBase = "https://www.youtube.com/oembed"

func (f *Fetcher) youtube(ctx context.Context, u *url.URL, id string) (*Preview, error) {
	q := url.Values{"url": {"https://www.youtube.com/watch?v=" + id}, "format": {"json"}}
	req, _ := http.NewRequestWithContext(ctx, "GET", oembedBase+"?"+q.Encode(), nil)
	req.Header.Set("User-Agent", ua)
	res, err := f.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("youtube said %d (private or removed video?)", res.StatusCode)
	}
	var o struct {
		Title        string `json:"title"`
		AuthorName   string `json:"author_name"`
		ThumbnailURL string `json:"thumbnail_url"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&o); err != nil {
		return nil, err
	}
	p := &Preview{URL: u.String(), Site: "YouTube", Title: clean(o.Title, 200), Description: clean(o.AuthorName, 100), Video: &Video{Provider: "youtube", ID: id, Start: startSeconds(u)}}
	if strings.HasPrefix(o.ThumbnailURL, "https://") {
		p.Image = o.ThumbnailURL
	} else {
		p.Image = "https://i.ytimg.com/vi/" + id + "/hqdefault.jpg"
	}
	return p, nil
}

// startSeconds reads ?t=90, ?t=1m30s or ?start=90.
func startSeconds(u *url.URL) int {
	v := u.Query().Get("t")
	if v == "" {
		v = u.Query().Get("start")
	}
	v = strings.TrimSuffix(v, "s")
	total, cur := 0, 0
	for _, c := range v {
		switch {
		case c >= '0' && c <= '9':
			cur = cur*10 + int(c-'0')
		case c == 'h':
			total += cur * 3600
			cur = 0
		case c == 'm':
			total += cur * 60
			cur = 0
		default:
			return 0
		}
	}
	if total+cur > 24*3600 {
		return 0
	}
	return total + cur
}
