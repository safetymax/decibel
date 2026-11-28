package musicbot

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"decibel/internal/app"
	"decibel/internal/builtinbot"
	"decibel/botkit"
)

// Manager runs the music bot while [musicbot] enabled is on (the admin panel switch), and stops it when
// it is turned off. The bot's key lives in <data>/musicbot.key, so it stays the same member.
type Manager struct {
	A  *app.App
	YT *YTDLP

	mu     sync.Mutex
	bot    *Bot
	client *botkit.Client
	cancel context.CancelFunc
	name   string
	err    string
}

func New(a *app.App) *Manager {
	dir := a.C().Server.DataDir
	fixed := a.C().MusicBot.YTDLPPath
	if v := os.Getenv("DECIBEL_YTDLP"); a.Dev && v != "" {
		fixed = v // tests only (tools/e2e/fake-ytdlp.sh), never outside --dev
	}
	return &Manager{A: a, YT: &YTDLP{Fixed: fixed, BinDir: filepath.Join(dir, "bin")}}
}

func (m *Manager) Name() string {
	if n := strings.TrimSpace(m.A.C().MusicBot.Name); n != "" {
		return n
	}
	return "Music"
}

// Run follows the config until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		m.reconcile(ctx)
		select {
		case <-ctx.Done():
			m.stop()
			return
		case <-t.C:
		}
	}
}

func (m *Manager) reconcile(ctx context.Context) {
	want := m.A.C().MusicBot.Enabled
	m.mu.Lock()
	running := m.bot != nil
	b, c, oldName := m.bot, m.client, m.name
	m.mu.Unlock()
	switch {
	case want && !running:
		if err := m.start(ctx); err != nil {
			log.Printf("musicbot: %v", err)
			m.mu.Lock()
			m.err = err.Error()
			m.mu.Unlock()
		}
	case !want && running:
		m.stop()
	case running && oldName != m.Name() && c.Connected():
		b.name = m.Name()
		m.mu.Lock()
		m.name = b.name
		m.mu.Unlock()
		go b.onWelcome(c.Welcome()) // re-sign the profile with the new name
	}
}

func (m *Manager) start(parent context.Context) error {
	key, err := builtinbot.Key(m.A, "musicbot")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	c, join, err := builtinbot.Connect(ctx, m.A, key)
	if err != nil {
		cancel()
		return err
	}
	b := newBot(c, m.YT, m.Name())
	c.OnWelcome = b.onWelcome
	c.OnEvent = b.onEvent
	go func() {
		if err := c.Run(ctx, join); err != nil && ctx.Err() == nil {
			log.Printf("musicbot: stopped: %v", err)
			b.setStatus("stopped: " + err.Error())
		}
	}()
	go b.aloneLoop(ctx)
	go func() { // fetch yt-dlp now, so the first !play is quick
		pctx, pcancel := context.WithTimeout(ctx, 5*time.Minute)
		defer pcancel()
		if _, err := m.YT.Path(pctx); err != nil {
			log.Printf("musicbot: yt-dlp: %v", err)
		}
	}()
	m.mu.Lock()
	m.bot, m.client, m.cancel, m.name, m.err = b, c, cancel, m.Name(), ""
	m.mu.Unlock()
	log.Printf("musicbot: started as %q", m.Name())
	return nil
}

func (m *Manager) stop() {
	m.mu.Lock()
	b, cancel := m.bot, m.cancel
	m.bot, m.client, m.cancel = nil, nil, nil
	m.mu.Unlock()
	if b != nil {
		b.leave("")
	}
	if cancel != nil {
		cancel()
		log.Printf("musicbot: stopped")
	}
}

// Bot returns the running bot (nil when off); tests and the debug page use it.
func (m *Manager) Bot() *Bot { m.mu.Lock(); defer m.mu.Unlock(); return m.bot }

// Status for the admin panel.
func (m *Manager) Status() map[string]any {
	m.mu.Lock()
	b, errText := m.bot, m.err
	m.mu.Unlock()
	st, ver := m.YT.Status()
	out := map[string]any{"running": b != nil, "ytdlp": st, "ytdlp_version": ver, "ffmpeg": HasFFmpeg(), "error": errText}
	if b != nil {
		out["status"] = b.Status()
	}
	return out
}

func (m *Manager) UpdateYTDLP(ctx context.Context) error { return m.YT.Update(ctx) }
