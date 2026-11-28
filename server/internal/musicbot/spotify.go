package musicbot

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Spotify links: Spotify's audio can't be played by anyone but Spotify, so a single track link is looked up
// on its public page (title + artist) and the matching song plays from YouTube. Albums, playlists and the
// rest aren't supported (they would need the host's Spotify developer keys).

// SpotifyKind classifies a Spotify link: "track", "album", "playlist", "artist", "show", "episode", or "".
func SpotifyKind(raw string) (kind, id string) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "spotify:") {
		f := strings.Split(raw, ":")
		if len(f) == 3 {
			return f[1], f[2]
		}
		return "", ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Host != "open.spotify.com" && u.Host != "spotify.link" && !strings.HasSuffix(u.Host, ".spotify.com")) {
		return "", ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 2 && strings.HasPrefix(parts[0], "intl-") { // /intl-de/track/ID
		parts = parts[1:]
	}
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	return "", ""
}

var spotifyID = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)
var metaRE = regexp.MustCompile(`<meta (?:property|name)="(og:title|og:description|music:musician_description)" content="([^"]*)"`)

// spotifyBase is the page address (tests point it elsewhere).
var spotifyBase = "https://open.spotify.com/track/"

// SpotifySearch turns a Spotify track id into YouTube search words ("Artist - Title").
func SpotifySearch(ctx context.Context, c *http.Client, id string) (string, error) {
	if !spotifyID.MatchString(id) {
		return "", errors.New("that Spotify link looks broken")
	}
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second}
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", spotifyBase+id, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; decibel-server)")
	res, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("Spotify answered %d", res.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return spotifyQuery(string(b))
}

func spotifyQuery(page string) (string, error) {
	var title, desc, artist string
	for _, m := range metaRE.FindAllStringSubmatch(page, -1) {
		v := strings.TrimSpace(html.UnescapeString(m[2]))
		switch m[1] {
		case "og:title":
			title = v
		case "og:description":
			desc = v
		case "music:musician_description":
			artist = v
		}
	}
	if artist == "" && desc != "" { // "Artist · Album · Song · 1987"
		artist = strings.TrimSpace(strings.SplitN(desc, "·", 2)[0])
	}
	if title == "" {
		return "", errors.New("Spotify didn't say which song that is")
	}
	if artist == "" {
		return title, nil
	}
	return artist + " - " + title, nil
}
