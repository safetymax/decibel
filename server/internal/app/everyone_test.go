package app

import (
	"encoding/json"
	"testing"

	"decibel/internal/hub/hubtest"
)

// @everyone / @here notify only when the sender has MENTION_EVERYONE; otherwise they become plain text.
func TestEveryoneMentionNeedsPermission(t *testing.T) {
	e := newEnv(t)
	b := e.join(2)
	ch := e.firstChannel()
	send := func(c *hubtest.Client, body string) string {
		var out struct{ Message struct{ Body string } }
		json.Unmarshal(mustT(t)(c.Request("msg.send", map[string]any{"channel_id": ch, "body": body})), &out)
		return out.Message.Body
	}
	if got := send(e.owner, "<@everyone> raid at 8"); got != "<@everyone> raid at 8" {
		t.Fatalf("owner: %q", got)
	}
	if got := send(b, "<@everyone> and <@here> hi"); got != "@everyone and @here hi" {
		t.Fatalf("member without permission: %q", got)
	}
}
