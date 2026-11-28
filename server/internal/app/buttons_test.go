package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMessageButtons(t *testing.T) {
	e := newEnv(t)
	ch := e.firstChannel()
	bot, b := e.join(2), e.join(3)
	btns := []map[string]any{{"id": "pause", "label": "Pause", "icon": "pause", "style": "primary"}, {"id": "skip", "label": "Skip"}}
	// people can't add buttons
	_, er := b.Request("msg.send", map[string]any{"channel_id": ch, "body": "hi", "buttons": btns})
	wantErr(t, er, "forbidden")
	mustT(t)(bot.Request("profile.set", signedProfile(bot, e.app.FP, 10, `"bot":true,`)))
	_, er = bot.Request("msg.send", map[string]any{"channel_id": ch, "body": "x", "buttons": []map[string]any{{"id": "bad id!", "label": "x"}}})
	wantErr(t, er, "bad_request")
	var sent struct {
		Message struct {
			ID      int64
			Buttons []struct{ ID string }
		}
	}
	json.Unmarshal(mustT(t)(bot.Request("msg.send", map[string]any{"channel_id": ch, "body": "Now playing", "buttons": btns})), &sent)
	if len(sent.Message.Buttons) != 2 {
		t.Fatalf("buttons %+v", sent)
	}
	// history carries them
	h := mustT(t)(b.Request("msg.history", map[string]any{"channel_id": ch}))
	if !strings.Contains(string(h), `"buttons":[{"id":"pause"`) {
		t.Fatalf("history lacks buttons: %s", h)
	}
	// a press goes to the bot only
	mustT(t)(b.Request("msg.press", map[string]any{"message_id": sent.Message.ID, "button": "skip"}))
	p, ok := bot.Next("msg.pressed", 2*time.Second)
	if !ok || !strings.Contains(string(p), `"button":"skip"`) || !strings.Contains(string(p), tok(b)) {
		t.Fatalf("bot got no press: %s", p)
	}
	if _, ok := e.owner.Next("msg.pressed", 300*time.Millisecond); ok {
		t.Fatal("press leaked to others")
	}
	_, er = b.Request("msg.press", map[string]any{"message_id": sent.Message.ID, "button": "nope"})
	wantErr(t, er, "not_found")
	// edit: change buttons, then remove
	r := mustT(t)(bot.Request("msg.edit", map[string]any{"id": sent.Message.ID, "body": "Paused", "buttons": []map[string]any{{"id": "play", "label": "Play"}}}))
	if !strings.Contains(string(r), `"id":"play"`) {
		t.Fatalf("edit %s", r)
	}
	r = mustT(t)(bot.Request("msg.edit", map[string]any{"id": sent.Message.ID, "body": "Stopped", "buttons": []any{}}))
	if strings.Contains(string(r), `"buttons"`) {
		t.Fatalf("buttons not removed: %s", r)
	}
	// deleted message
	mustT(t)(bot.Request("msg.delete", map[string]any{"id": sent.Message.ID}))
	_, er = b.Request("msg.press", map[string]any{"message_id": sent.Message.ID, "button": "play"})
	wantErr(t, er, "not_found")
}
