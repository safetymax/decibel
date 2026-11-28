package export

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"decibel/internal/store"
)

func TestExport(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ch, _ := st.CreateChannel(store.Channel{Kind: "text", Name: "general"})
	pub, _, _ := ed25519.GenerateKey(nil)
	root, _ := st.CreateMessage(ch, pub, "raid <b>plan</b>?", nil, nil)
	st.CreateMessageIn(ch, &root.ID, pub, "8pm", nil, nil)
	for i := 0; i < 130; i++ { // more than one page
		st.CreateMessage(ch, pub, "filler", nil, nil)
	}
	out := filepath.Join(dir, "out")
	n, err := Run(st, "Test <Server>", out)
	if err != nil || n != 132 {
		t.Fatalf("exported %d (%v)", n, err)
	}
	b, _ := os.ReadFile(filepath.Join(out, "channel-1-general.json"))
	var c Channel
	json.Unmarshal(b, &c)
	if len(c.Messages) != 131 || c.Messages[0].Body != "raid <b>plan</b>?" || len(c.Messages[0].Thread) != 1 {
		t.Fatalf("json: %d messages, first %+v", len(c.Messages), c.Messages[0])
	}
	h, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if !strings.Contains(string(h), "raid &lt;b&gt;plan&lt;/b&gt;?") || strings.Contains(string(h), "<b>plan</b>") || !strings.Contains(string(h), "Test &lt;Server&gt;") {
		t.Fatal("html is not escaped")
	}
}
