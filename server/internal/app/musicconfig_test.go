package app

import "testing"

// The yt-dlp path names a program the server runs: never settable remotely.
func TestYTDLPPathNotPatchable(t *testing.T) {
	e := newEnv(t)
	if _, err := e.app.PatchConfig(nil, true, map[string]any{"musicbot": map[string]any{"enabled": true, "ytdlp_path": "/tmp/evil"}}, nil); err != nil {
		t.Fatal(err)
	}
	if c := e.app.C(); c.MusicBot.YTDLPPath != "" || !c.MusicBot.Enabled {
		t.Fatalf("musicbot %+v", c.MusicBot)
	}
}
