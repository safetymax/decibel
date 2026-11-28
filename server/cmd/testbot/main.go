// testbot: a small Decibel bot for testing the bot path (M4a) on a real server. It joins by invite
// once (key kept in --data), shows the Bot tag, and answers commands in channels it can see:
//   !help  !ping  !roll [sides]  !echo <text>  !react  !poll Question | A | B  !whoami
// It never answers itself or other bots, and stays quiet otherwise.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"decibel/botkit"
	"decibel/internal/profile"
	"decibel/internal/proto"
)

type state struct {
	Host string `json:"host"`
	FP   string `json:"fp"`
}

type msg struct {
	ID        int64  `json:"id"`
	ChannelID int64  `json:"channel_id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	Webhook   string `json:"webhook"`
}

func main() {
	data := flag.String("data", "./testbot-data", "folder for the bot's key and server")
	invite := flag.String("invite", "", "decibel:// invite (first run only)")
	name := flag.String("name", "Test Bot", "display name")
	home := flag.String("channel", "bot-test", "the only channel it answers in (created when missing and allowed); empty = every channel")
	insecure := flag.Bool("insecure-tls", false, "accept self-signed certificates (the server is still pinned by fingerprint)")
	flag.Parse()
	os.MkdirAll(*data, 0o700)
	key := loadKey(filepath.Join(*data, "key.seed"))
	var st state
	b, _ := os.ReadFile(filepath.Join(*data, "server.json"))
	json.Unmarshal(b, &st)
	var join *proto.Join
	if *invite != "" {
		inv, err := botkit.ParseInvite(*invite)
		if err != nil {
			log.Fatal(err)
		}
		st = state{Host: inv.Host, FP: inv.FP}
		b, _ := json.Marshal(st)
		os.WriteFile(filepath.Join(*data, "server.json"), b, 0o600)
		join = &proto.Join{Invite: inv.Code, AcceptRules: true}
	}
	if st.Host == "" {
		log.Fatal("first run needs --invite")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := &botkit.Client{Host: st.Host, FP: st.FP, Key: key, InsecureTLS: *insecure}
	bots := map[string]bool{}
	var homeID int64
	var mu sync.Mutex
	c.OnWelcome = func(w json.RawMessage) {
		var wl struct {
			Channels []struct {
				ID   int64  `json:"id"`
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"channels"`
			Members []struct {
				Token   string `json:"token"`
				Profile string `json:"profile"`
			} `json:"members"`
		}
		json.Unmarshal(w, &wl)
		mu.Lock()
		for _, m := range wl.Members {
			var p struct{ Bot bool }
			json.Unmarshal([]byte(m.Profile), &p)
			bots[m.Token] = p.Bot
		}
		homeID = 0
		for _, ch := range wl.Channels {
			if ch.Kind == "text" && ch.Name == *home {
				homeID = ch.ID
			}
		}
		mu.Unlock()
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := c.SetProfile(cctx, profile.Profile{Name: *name, Accent: "#9db7d5", Status: "Type !help", Bio: "A test bot. Commands: !help !ping !roll !echo !react !poll !whoami", Bot: true}); err != nil {
			log.Printf("profile: %v", err)
		}
		if *home != "" && homeID == 0 {
			r, err := c.Request(cctx, "channel.create", map[string]any{"kind": "text", "name": *home, "topic": "Try the test bot: type !help"})
			if err != nil {
				log.Printf("no #%s and can't create it (%v): staying quiet", *home, err)
			} else {
				var out struct{ Channel struct{ ID int64 } }
				json.Unmarshal(r, &out)
				mu.Lock()
				homeID = out.Channel.ID
				mu.Unlock()
			}
		}
		log.Printf("connected as %s", c.Token())
	}
	last := map[int64]time.Time{}
	c.OnEvent = func(t string, d json.RawMessage) {
		switch t {
		case "profile.update":
			var u struct {
				Token   string `json:"token"`
				Profile string `json:"profile"`
			}
			json.Unmarshal(d, &u)
			var p struct{ Bot bool }
			json.Unmarshal([]byte(u.Profile), &p)
			mu.Lock()
			bots[u.Token] = p.Bot
			mu.Unlock()
		case "msg.new":
			var e struct{ Message msg }
			json.Unmarshal(d, &e)
			m := e.Message
			mu.Lock()
			isBot := bots[m.Author] || (*home != "" && m.ChannelID != homeID)
			tooSoon := time.Since(last[m.ChannelID]) < time.Second
			if !tooSoon {
				last[m.ChannelID] = time.Now()
			}
			mu.Unlock()
			if m.Author == c.Token() || m.Webhook != "" || isBot || !strings.HasPrefix(m.Body, "!") || tooSoon {
				return
			}
			go answer(ctx, c, m)
		}
	}
	if err := c.Run(ctx, join); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func answer(ctx context.Context, c *botkit.Client, m msg) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd, arg, _ := strings.Cut(strings.TrimSpace(m.Body), " ")
	arg = strings.TrimSpace(arg)
	say := func(text string) {
		if _, err := c.Request(ctx, "msg.send", map[string]any{"channel_id": m.ChannelID, "body": text, "reply_to": m.ID}); err != nil {
			log.Printf("send: %v", err)
		}
	}
	switch strings.ToLower(cmd) {
	case "!help":
		say("Commands: `!ping`, `!roll [sides]`, `!echo text`, `!react`, `!poll Question | A | B`, `!whoami`")
	case "!ping":
		t := time.Now()
		_, err := c.Request(ctx, "msg.history", map[string]any{"channel_id": m.ChannelID, "limit": 1})
		if err != nil {
			say("pong")
			return
		}
		say(fmt.Sprintf("pong (%d ms round trip)", time.Since(t).Milliseconds()))
	case "!roll":
		sides := int64(6)
		if n, err := strconv.ParseInt(arg, 10, 64); err == nil && n >= 2 && n <= 1_000_000 {
			sides = n
		}
		r, _ := rand.Int(rand.Reader, big.NewInt(sides))
		say(fmt.Sprintf("rolled **%d** (1-%d)", r.Int64()+1, sides))
	case "!echo":
		if arg == "" {
			arg = "(nothing to echo)"
		}
		// Plain text only: mentions are defused so the bot can't be used to ping people.
		say(strings.NewReplacer("<@", "<​@", "<#", "<​#").Replace(arg))
	case "!react":
		if _, err := c.Request(ctx, "react.toggle", map[string]any{"message_id": m.ID, "emoji": "👍"}); err != nil {
			say("could not react: " + err.Error())
		}
	case "!poll":
		parts := strings.Split(arg, "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) < 3 {
			say("Usage: `!poll Question | Option A | Option B`")
			return
		}
		if _, err := c.Request(ctx, "msg.send", map[string]any{"channel_id": m.ChannelID, "poll": map[string]any{"question": parts[0], "options": parts[1:]}}); err != nil {
			say("could not make the poll: " + err.Error())
		}
	case "!whoami":
		say(fmt.Sprintf("you are <@%s>, I am a bot (%s)", m.Author, c.Token()[:12]+"…"))
	}
}

func loadKey(path string) ed25519.PrivateKey {
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		return ed25519.NewKeyFromSeed(b)
	}
	seed := make([]byte, 32)
	rand.Read(seed)
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		log.Fatal(err)
	}
	return ed25519.NewKeyFromSeed(seed)
}
