package app

import (
	"testing"
)

// Stage: the owner (mute rights) speaks, a member joins as a listener, raises a hand, gets invited
// up, steps down; members can't invite others; turning stage off makes everyone a speaker.
func TestStage(t *testing.T) {
	e, ch := voiceEnv(t)
	b := e.join(2)
	c := e.join(3)
	mustT(t)(e.owner.Request("channel.update", map[string]any{"id": ch, "stage": true, "user_limit": 0}))
	mustT(t)(e.owner.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(b.Request("voice.join", map[string]any{"channel_id": ch}))
	mustT(t)(c.Request("voice.join", map[string]any{"channel_id": ch}))
	role := func(token string) (listener, hand bool) {
		for _, p := range e.app.Voice.Participants(ch) {
			if p.Token == token {
				return p.Listener, p.Hand
			}
		}
		t.Fatalf("%s not in voice", token)
		return
	}
	if l, _ := role(tok(e.owner)); l {
		t.Fatal("the owner should start as a speaker")
	}
	if l, _ := role(tok(b)); !l {
		t.Fatal("a member should start in the audience")
	}
	mustT(t)(b.Request("stage.hand", map[string]any{"up": true}))
	if _, h := role(tok(b)); !h {
		t.Fatal("hand not raised")
	}
	_, er := c.Request("stage.speaker", map[string]any{"token": tok(b), "on": true})
	wantErr(t, er, "forbidden")
	mustT(t)(e.owner.Request("stage.speaker", map[string]any{"token": tok(b), "on": true}))
	if l, h := role(tok(b)); l || h {
		t.Fatal("invited member should speak with the hand down")
	}
	mustT(t)(b.Request("stage.speaker", map[string]any{"token": tok(b), "on": false}))
	if l, _ := role(tok(b)); !l {
		t.Fatal("stepping down should make a listener")
	}
	_, er = c.Request("stage.speaker", map[string]any{"token": tok(c), "on": true})
	wantErr(t, er, "forbidden") // can't put yourself on stage
	mustT(t)(e.owner.Request("channel.update", map[string]any{"id": ch, "stage": false}))
	if l, _ := role(tok(c)); l {
		t.Fatal("stage off: everyone speaks")
	}
	_, er = b.Request("stage.hand", map[string]any{"up": true})
	wantErr(t, er, "not_found")
}
