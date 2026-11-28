package musicbot

import "testing"

func TestSpotifyKind(t *testing.T) {
	for in, want := range map[string]string{
		"https://open.spotify.com/track/4cOdK2wGLETKBW3PvgPWqT?si=abc":  "track 4cOdK2wGLETKBW3PvgPWqT",
		"https://open.spotify.com/intl-de/track/4cOdK2wGLETKBW3PvgPWqT": "track 4cOdK2wGLETKBW3PvgPWqT",
		"spotify:track:4cOdK2wGLETKBW3PvgPWqT":                          "track 4cOdK2wGLETKBW3PvgPWqT",
		"https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M":      "playlist 37i9dQZF1DXcBWIGoYBM5M",
		"https://open.spotify.com/album/1A2GTWGtFfWp7KSQTwWOyo":         "album 1A2GTWGtFfWp7KSQTwWOyo",
		"https://www.youtube.com/watch?v=jNQXAC9IVRw":                   " ",
		"never gonna give you up":                                       " ",
	} {
		k, id := SpotifyKind(in)
		if k+" "+id != want {
			t.Errorf("%s: %q %q", in, k, id)
		}
	}
}

func TestSpotifyQuery(t *testing.T) {
	page := `<meta property="og:title" content="Never Gonna Give You Up"/><meta property="og:description" content="Rick Astley · Whenever You Need Somebody · Song · 1987"/><meta name="music:musician_description" content="Rick Astley"/>`
	if q, err := spotifyQuery(page); err != nil || q != "Rick Astley - Never Gonna Give You Up" {
		t.Fatal(q, err)
	}
	if q, _ := spotifyQuery(`<meta property="og:title" content="Tom &amp; Jerry"/><meta property="og:description" content="Band · X · Song · 2001"/>`); q != "Band - Tom & Jerry" {
		t.Fatal(q)
	}
	if _, err := spotifyQuery("<html></html>"); err == nil {
		t.Fatal("empty page accepted")
	}
}
