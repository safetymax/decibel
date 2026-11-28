// Package musicbot is Decibel's official music bot, built into the server: a host turns it on in the admin
// panel, and it plays YouTube audio (and single Spotify songs, found on YouTube) into voice channels.
// It is an ordinary member with its own key and a "bot" profile, connected to its own server through an
// in-memory connection, so it uses exactly the public bot API (botkit + botkit/voice) and the members'
// permissions apply to it like to anyone.
package musicbot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"decibel/botkit"
	"decibel/botkit/voice"
	"decibel/internal/profile"
	"decibel/internal/proto"
)

const (
	prefix      = "!"
	idleLeave   = 3 * time.Minute // alone in the room, or nothing to play, for this long -> leave
	playlistMax = 25
)

// Bot is one running music bot.
type Bot struct {
	returned atomic.Bool // the current song's playTrack has returned (stall watchdog)
	c        *botkit.Client
	yt       *YTDLP
	http     *http.Client
	name     string

	mu       sync.Mutex
	me       string
	voiceOf  map[string]int64  // member token -> voice channel they are in
	names    map[string]string // member token -> display name
	q        Queue
	vc       *voice.Conn
	room     int64
	text     int64 // where the now-playing card goes (the room's own chat)
	card     int64 // the now-playing message
	wake     chan struct{}
	skipNow  context.CancelFunc
	lastBusy time.Time
	status   string
	cardMu   sync.Mutex // one card update at a time (else two cards get posted)
}

func newBot(c *botkit.Client, yt *YTDLP, name string) *Bot {
	return &Bot{c: c, yt: yt, name: name, http: &http.Client{Timeout: 10 * time.Second}, voiceOf: map[string]int64{}, names: map[string]string{}, wake: make(chan struct{}, 1), status: "starting"}
}

// Status for the admin panel: "online, playing in Lounge" etc.
func (b *Bot) Status() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.status
}

func (b *Bot) setStatus(s string) { b.mu.Lock(); b.status = s; b.mu.Unlock() }

func (b *Bot) onWelcome(w json.RawMessage) {
	var wel struct {
		Members []struct {
			Token   string `json:"token"`
			Profile string `json:"profile"`
		} `json:"members"`
		Voice map[string][]struct {
			Token string `json:"token"`
		} `json:"voice"`
	}
	json.Unmarshal(w, &wel)
	b.mu.Lock()
	b.me = b.c.Token()
	for _, m := range wel.Members {
		b.names[m.Token] = profileName(m.Profile)
	}
	b.voiceOf = map[string]int64{}
	for ch, ps := range wel.Voice {
		id, _ := strconv.ParseInt(ch, 10, 64)
		for _, p := range ps {
			b.voiceOf[p.Token] = id
		}
	}
	b.status = "online, waiting for !play"
	b.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := b.c.SetProfile(ctx, profile.Profile{Name: b.name, Accent: "#ff8f7e", Status: "Type !play", Bot: true, Bio: "Decibel's music bot: plays YouTube songs in voice channels. Type !help in a channel."}); err != nil {
		log.Printf("musicbot: profile: %v", err)
	}
}

func profileName(doc string) string {
	var p struct {
		Name string `json:"name"`
	}
	json.Unmarshal([]byte(doc), &p)
	return p.Name
}

func (b *Bot) nameOf(tok string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n := b.names[tok]; n != "" {
		return n
	}
	return "someone"
}

func (b *Bot) onEvent(t string, d json.RawMessage) {
	switch t {
	case "voice.update":
		var u struct {
			ChannelID    int64 `json:"channel_id"`
			Participants []struct {
				Token string `json:"token"`
			} `json:"participants"`
		}
		if json.Unmarshal(d, &u) != nil {
			return
		}
		b.mu.Lock()
		for tok, ch := range b.voiceOf {
			if ch == u.ChannelID {
				delete(b.voiceOf, tok)
			}
		}
		for _, p := range u.Participants {
			b.voiceOf[p.Token] = u.ChannelID
		}
		b.mu.Unlock()
	case "members.update":
		var u struct {
			Member struct {
				Token   string `json:"token"`
				Profile string `json:"profile"`
			} `json:"member"`
		}
		if json.Unmarshal(d, &u) == nil && u.Member.Token != "" {
			b.mu.Lock()
			b.names[u.Member.Token] = profileName(u.Member.Profile)
			b.mu.Unlock()
		}
	case "profile.update":
		var u struct {
			Token   string `json:"token"`
			Profile string `json:"profile"`
		}
		if json.Unmarshal(d, &u) == nil && u.Token != "" {
			b.mu.Lock()
			b.names[u.Token] = profileName(u.Profile)
			b.mu.Unlock()
		}
	case "msg.new":
		var m struct {
			Message struct {
				ID        int64  `json:"id"`
				ChannelID int64  `json:"channel_id"`
				Author    string `json:"author"`
				Body      string `json:"body"`
				Webhook   string `json:"webhook"`
			} `json:"message"`
		}
		if json.Unmarshal(d, &m) != nil || m.Message.Author == b.c.Token() || m.Message.Webhook != "" {
			return
		}
		if cmd, arg, ok := ParseCommand(m.Message.Body, prefix); ok {
			go b.command(m.Message.ChannelID, m.Message.ID, m.Message.Author, cmd, arg)
		}
	case "msg.pressed":
		var p struct {
			MessageID int64  `json:"message_id"`
			ChannelID int64  `json:"channel_id"`
			Button    string `json:"button"`
			By        string `json:"by"`
		}
		if json.Unmarshal(d, &p) == nil {
			go b.press(p.ChannelID, p.MessageID, p.By, p.Button)
		}
	}
}

func (b *Bot) reply(ch, to int64, text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := map[string]any{"channel_id": ch, "body": text}
	if to != 0 {
		req["reply_to"] = to
	}
	_, err := b.c.Request(ctx, "msg.send", req)
	var pe *proto.Error
	if errors.As(err, &pe) && pe.Code == "rate_limited" && pe.RetryMs > 0 && pe.RetryMs <= 8000 {
		time.Sleep(time.Duration(pe.RetryMs) * time.Millisecond) // new members write slowly at first
		_, err = b.c.Request(ctx, "msg.send", req)
	}
	if err != nil {
		log.Printf("musicbot: reply: %v", err)
	}
}

// command runs one chat command from a member.
func (b *Bot) command(ch, msgID int64, by, cmd, arg string) {
	if cmd == "help" {
		b.reply(ch, msgID, helpText)
		return
	}
	b.mu.Lock()
	userRoom := b.voiceOf[by]
	room := b.room
	b.mu.Unlock()
	if cmd != "queue" && cmd != "nowplaying" {
		if userRoom == 0 {
			b.reply(ch, msgID, "Join a voice channel first, then ask again.")
			return
		}
		if room != 0 && room != userRoom {
			b.reply(ch, msgID, "I'm playing in another voice channel right now. Join that one, or ask there.")
			return
		}
	}
	switch cmd {
	case "play":
		b.play(ch, msgID, by, userRoom, arg)
	case "pause", "resume":
		b.mu.Lock()
		ok := b.q.Now != nil
		if ok {
			b.q.Paused = cmd == "pause"
		}
		b.mu.Unlock()
		if !ok {
			b.reply(ch, msgID, "Nothing is playing.")
			return
		}
		b.updateCard()
	case "skip":
		if !b.skip() {
			b.reply(ch, msgID, "Nothing is playing.")
		}
	case "stop", "clear":
		b.mu.Lock()
		b.q.Next = nil
		if cmd == "stop" {
			b.q.Paused = false
		}
		b.mu.Unlock()
		if cmd == "stop" {
			b.leave("Stopped, and I left the voice channel. `!play` brings me back.") // (Max: a stopped bot leaves)
			return
		}
		b.reply(ch, msgID, "The queue is empty.")
	case "queue", "nowplaying":
		b.mu.Lock()
		q := Queue{Now: b.q.Now, Next: append([]Track(nil), b.q.Next...), Paused: b.q.Paused}
		b.mu.Unlock()
		if cmd == "nowplaying" {
			q.Next = nil
		}
		b.reply(ch, msgID, QueueText(&q, b.nameOf))
	case "remove":
		n, _ := strconv.Atoi(arg)
		b.mu.Lock()
		t, ok := b.q.Remove(n)
		b.mu.Unlock()
		if !ok {
			b.reply(ch, msgID, "Which one? `!queue` numbers the songs; then e.g. `!remove 2`.")
			return
		}
		b.reply(ch, msgID, "Took out "+t.Title+".")
		b.updateCard()
	case "leave":
		b.leave("Bye!")
	}
}

// resolve turns what someone typed into tracks.
func (b *Bot) resolve(ctx context.Context, arg string) ([]Track, error) {
	arg = strings.Trim(strings.TrimSpace(arg), "<>")
	if arg == "" {
		return nil, errors.New("Play what? `!play` and a YouTube link or the name of a song.")
	}
	if kind, id := SpotifyKind(arg); kind != "" {
		if kind != "track" {
			return nil, errors.New("Spotify playlists and albums don't work, only single songs. Paste a song link, or a YouTube playlist.")
		}
		q, err := SpotifySearch(ctx, b.http, id)
		if err != nil {
			return nil, fmt.Errorf("Couldn't read that Spotify link (%v).", err)
		}
		return b.yt.Lookup(ctx, q, 1)
	}
	if strings.HasPrefix(arg, "http://") {
		arg = "https://" + strings.TrimPrefix(arg, "http://")
	}
	if strings.HasPrefix(arg, "https://") && !isYouTube(arg) {
		return nil, errors.New("I can play YouTube links, Spotify song links, or song names.")
	}
	return b.yt.Lookup(ctx, arg, playlistMax)
}

func isYouTube(u string) bool {
	for _, h := range []string{"https://www.youtube.com/", "https://youtube.com/", "https://m.youtube.com/", "https://music.youtube.com/", "https://youtu.be/"} {
		if strings.HasPrefix(u, h) {
			return true
		}
	}
	return false
}

func (b *Bot) play(ch, msgID int64, by string, room int64, arg string) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ts, err := b.resolve(ctx, arg)
	if err != nil {
		msg := err.Error()
		if !strings.HasSuffix(msg, ".") {
			msg = "Couldn't find that: " + msg
		}
		b.reply(ch, msgID, msg)
		return
	}
	for i := range ts {
		ts[i].By = by
	}
	if err := b.ensureVoice(room); err != nil {
		b.reply(ch, msgID, "I couldn't join the voice channel: "+err.Error())
		return
	}
	b.mu.Lock()
	idle := b.q.Now == nil
	n := b.q.Add(ts)
	waiting := len(b.q.Next)
	b.mu.Unlock()
	switch {
	case n == 0:
		b.reply(ch, msgID, fmt.Sprintf("The queue is full (%d songs). Skip or `!remove` some first.", MaxQueue))
		return
	case len(ts) > 1:
		b.reply(ch, msgID, fmt.Sprintf("Added %d songs from the playlist.", n))
	case !idle:
		b.reply(ch, msgID, fmt.Sprintf("Added **%s** (%s), number %d in the queue.", ts[0].Title, Clock(ts[0].Duration), waiting))
	}
	select {
	case b.wake <- struct{}{}:
	default:
	}
	b.updateCard()
}

// ensureVoice joins (or moves to) a voice channel and starts the player.
func (b *Bot) ensureVoice(room int64) error {
	b.mu.Lock()
	if b.vc != nil && b.room == room {
		b.mu.Unlock()
		return nil
	}
	old := b.vc
	b.vc, b.room, b.text, b.card = nil, 0, 0, 0
	b.mu.Unlock()
	if old != nil {
		old.Leave()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	vc, err := voice.Join(ctx, b.c, room)
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.vc, b.room, b.text, b.lastBusy = vc, room, room, time.Now()
	b.mu.Unlock()
	go b.player(vc)
	go func() {
		if reason := <-vc.Ended(); reason != "" {
			b.mu.Lock()
			mine := b.vc == vc
			b.mu.Unlock()
			if mine {
				b.leave("")
			}
		}
	}()
	return nil
}

// rejoin replaces a broken voice connection with a new one in the same room, keeping the queue.
func (b *Bot) rejoin(old *voice.Conn) {
	b.mu.Lock()
	if b.vc != old {
		b.mu.Unlock()
		return
	}
	room, text := b.room, b.text
	b.vc = nil
	b.q.Advance() // the stuck song is skipped, the rest of the queue stays
	b.mu.Unlock()
	old.Leave()
	if err := b.ensureVoice(room); err != nil {
		log.Printf("musicbot: rejoin failed: %v", err)
		return
	}
	b.mu.Lock()
	b.text = text
	b.mu.Unlock()
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *Bot) skip() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.q.Now == nil {
		return false
	}
	b.q.Paused = false
	if b.skipNow != nil {
		b.skipNow()
	}
	return true
}

func (b *Bot) leave(say string) {
	b.mu.Lock()
	vc, text, card := b.vc, b.text, b.card
	b.vc, b.room, b.text, b.card = nil, 0, 0, 0
	b.q.Clear()
	if b.skipNow != nil {
		b.skipNow()
	}
	b.status = "online, waiting for !play"
	b.mu.Unlock()
	if vc != nil {
		vc.Leave()
	}
	if card != 0 {
		b.editCard(card, "Stopped playing. `!play` to start again.", nil)
	}
	if say != "" && text != 0 {
		b.reply(text, 0, say)
	}
}

// player plays the queue into one voice connection until the bot leaves it.
func (b *Bot) player(vc *voice.Conn) {
	for {
		b.mu.Lock()
		if b.vc != vc {
			b.mu.Unlock()
			return
		}
		t := b.q.Now
		if t == nil {
			t = b.q.Advance()
		}
		b.mu.Unlock()
		if t == nil {
			b.updateCard()
			if !b.waitWork(vc) {
				return
			}
			continue
		}
		b.setStatus(fmt.Sprintf("playing %q", t.Title))
		b.updateCard()
		ctx, cancel := context.WithCancel(context.Background())
		b.mu.Lock()
		b.skipNow = cancel
		b.mu.Unlock()
		log.Printf("musicbot: playing %s (%s)", t.ID, Clock(t.Duration))
		stalled := b.watchStall(ctx, cancel, vc, *t)
		began := time.Now()
		err := b.playTrack(ctx, vc, *t)
		b.returned.Store(true)
		cancel()
		if stalled.Load() {
			err = errors.New("the audio stopped coming; skipping it")
		}
		log.Printf("musicbot: %s ended after %s (%v)", t.ID, time.Since(began).Round(time.Second), err)
		b.mu.Lock()
		b.skipNow = nil
		if b.vc == vc && b.q.Now != nil && b.q.Now.ID == t.ID {
			b.q.Advance()
		}
		b.lastBusy = time.Now()
		text := b.text
		b.mu.Unlock()
		if err != nil && !errors.Is(err, context.Canceled) && text != 0 {
			b.reply(text, 0, fmt.Sprintf("Couldn't play **%s** (%s); skipping it.", t.Title, err))
		}
	}
}

// StallAfter: a song that sends no audio for this long (and isn't paused) is given up, so the queue
// moves on instead of going silent (Max 2026-11-27: a second song never started).
var StallAfter = 20 * time.Second

// watchStall cancels the song when no packet went out for StallAfter while not paused; the flag says so.
func (b *Bot) watchStall(ctx context.Context, cancel func(), vc *voice.Conn, t Track) *atomic.Bool {
	var stalled atomic.Bool
	b.returned.Store(false)
	go func() {
		last, lastAt := vc.Sent.Load(), time.Now()
		tk := time.NewTicker(StallAfter / 4)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
			}
			b.mu.Lock()
			paused := b.q.Paused
			b.mu.Unlock()
			if n := vc.Sent.Load(); n != last || paused {
				last, lastAt = n, time.Now()
				continue
			}
			if time.Since(lastAt) >= StallAfter {
				log.Printf("musicbot: %s stalled (no audio for %s after %d packets); skipping", t.ID, StallAfter, last)
				stalled.Store(true)
				cancel()
				// Stuck inside the voice connection itself (a skip can't reach it): start a fresh one.
				time.Sleep(5 * time.Second)
				if !b.returned.Load() {
					log.Printf("musicbot: player still stuck after the skip; rejoining voice with a new connection")
					b.rejoin(vc)
				}
				return
			}
		}
	}()
	return &stalled
}

func (b *Bot) playTrack(ctx context.Context, vc *voice.Conn, t Track) error {
	paused := func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.q.Paused }
	src, w, first, why, err := b.yt.openStream(ctx, t)
	if err != nil {
		return err
	}
	if w == nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if retryable(why) {
			return errors.New("YouTube refused the download three times in a row; try again in a minute")
		}
		if !HasFFmpeg() {
			if why == "" {
				why = "no Opus audio, and ffmpeg isn't installed to convert it"
			}
			return errors.New(why)
		}
		if src, err = b.yt.StreamConverted(ctx, t); err != nil {
			return err
		}
		w = voice.NewWebM(src)
		if first, err = w.Next(); err != nil {
			src.Close()
			return errors.New("couldn't convert the audio")
		}
	}
	defer src.Close()
	if err := vc.Write(first, voice.OpusDuration(first)); err != nil {
		return err
	}
	err = vc.Play(ctx, w, paused)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

// waitWork waits for new songs; leaves after idleLeave with nothing to do. False = left.
func (b *Bot) waitWork(vc *voice.Conn) bool {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-b.wake:
			return true
		case <-t.C:
			b.mu.Lock()
			still := b.vc == vc
			since := time.Since(b.lastBusy)
			b.mu.Unlock()
			if !still {
				return false
			}
			if since > idleLeave {
				b.leave("Nothing left to play, so I left the voice channel. `!play` brings me back.")
				return false
			}
		}
	}
}

// aloneLoop leaves when nobody else is in the bot's room for idleLeave.
func (b *Bot) aloneLoop(ctx context.Context) {
	var aloneSince time.Time
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		b.mu.Lock()
		room, others := b.room, 0
		for tok, ch := range b.voiceOf {
			if ch == room && tok != b.me {
				others++
			}
		}
		b.mu.Unlock()
		if room == 0 || others > 0 {
			aloneSince = time.Time{}
			continue
		}
		if aloneSince.IsZero() {
			aloneSince = time.Now()
		} else if time.Since(aloneSince) > idleLeave {
			aloneSince = time.Time{}
			b.leave("Everyone left, so I did too.")
		}
	}
}

// ---- the now-playing card: a message with buttons in the room's chat, pinned in the voice room ----

func (b *Bot) cardContent() (string, []map[string]any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.q.Now == nil {
		return "Nothing playing. `!play` and a YouTube link or song name.", nil
	}
	t := b.q.Now
	state := "Now playing"
	if b.q.Paused {
		state = "Paused"
	}
	next := "Nothing queued after this."
	if n := len(b.q.Next); n > 0 {
		next = fmt.Sprintf("Up next: %s%s", b.q.Next[0].Title, map[bool]string{true: fmt.Sprintf(" and %d more", n-1), false: ""}[n > 1])
	}
	who := b.names[t.By]
	if who == "" {
		who = "someone"
	}
	body := fmt.Sprintf("**%s:** %s (%s)\nasked for by %s · %s", state, t.Title, Clock(t.Duration), who, next)
	pp := map[string]any{"id": "pause", "label": "Pause", "icon": "pause", "style": "primary"}
	if b.q.Paused {
		pp = map[string]any{"id": "resume", "label": "Resume", "icon": "play", "style": "primary"}
	}
	return body, []map[string]any{pp, {"id": "skip", "label": "Skip"}, {"id": "stop", "label": "Stop", "style": "danger"}}
}

func (b *Bot) updateCard() {
	b.cardMu.Lock()
	defer b.cardMu.Unlock()
	b.mu.Lock()
	text, card, idle := b.text, b.card, b.q.Now == nil
	b.mu.Unlock()
	if text == 0 || card == 0 && idle {
		return // no card until something plays
	}
	body, buttons := b.cardContent()
	if card != 0 && b.editCard(card, body, buttons) == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := b.c.Request(ctx, "msg.send", map[string]any{"channel_id": text, "body": body, "buttons": buttons})
	if err != nil {
		log.Printf("musicbot: card: %v", err)
		return
	}
	var m struct{ Message struct{ ID int64 } }
	json.Unmarshal(r, &m)
	b.mu.Lock()
	b.card = m.Message.ID
	b.mu.Unlock()
	b.c.Request(ctx, "voice.card", map[string]any{"message_id": m.Message.ID})
}

func (b *Bot) editCard(id int64, body string, buttons []map[string]any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if buttons == nil {
		buttons = []map[string]any{}
	}
	_, err := b.c.Request(ctx, "msg.edit", map[string]any{"id": id, "body": body, "buttons": buttons})
	return err
}

func (b *Bot) press(ch, msgID int64, by, button string) {
	b.mu.Lock()
	ok := b.card == msgID && b.voiceOf[by] == b.room && b.room != 0
	b.mu.Unlock()
	if !ok {
		return // only people in the room control the music
	}
	switch button {
	case "pause", "resume":
		b.mu.Lock()
		if b.q.Now != nil {
			b.q.Paused = button == "pause"
		}
		b.mu.Unlock()
		b.updateCard()
	case "skip":
		b.skip()
	case "stop":
		b.leave("Stopped, and I left the voice channel. `!play` brings me back.")
	}
}
