package helperbot

import (
	"context"
	"encoding/json"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"decibel/botkit"
	"decibel/internal/app"
	"decibel/internal/builtinbot"
)

// Manager runs the helper bot while [helperbot] enabled is on (admin panel > Bots).
type Manager struct {
	A      *app.App
	mu     sync.Mutex
	bot    *Bot
	client *botkit.Client
	cancel context.CancelFunc
	name   string
}

func New(a *app.App) *Manager { return &Manager{A: a} }

func (m *Manager) Name() string {
	if n := strings.TrimSpace(m.A.C().HelperBot.Name); n != "" {
		return n
	}
	return "Helper"
}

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
	want := m.A.C().HelperBot.Enabled
	m.mu.Lock()
	b, c, name := m.bot, m.client, m.name
	m.mu.Unlock()
	switch {
	case want && b == nil:
		if err := m.start(ctx); err != nil {
			log.Printf("helperbot: %v", err)
		}
	case !want && b != nil:
		m.stop()
	case b != nil && name != m.Name() && c.Connected():
		m.mu.Lock()
		m.name = m.Name()
		b.name = m.name
		m.mu.Unlock()
		go b.onState(c.Welcome(), true)
	}
}

func (m *Manager) start(parent context.Context) error {
	key, err := builtinbot.Key(m.A, "helperbot")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	c, join, err := builtinbot.Connect(ctx, m.A, key)
	if err != nil {
		cancel()
		return err
	}
	b := newBot(c, filepath.Join(m.A.C().Server.DataDir, "helperbot.json"), m.Name())
	c.OnWelcome = func(w json.RawMessage) { b.onState(w, true) }
	c.OnEvent = b.onEvent
	go func() {
		if err := c.Run(ctx, join); err != nil && ctx.Err() == nil {
			log.Printf("helperbot: stopped: %v", err)
		}
	}()
	go b.remindLoop(ctx)
	m.mu.Lock()
	m.bot, m.client, m.cancel, m.name = b, c, cancel, m.Name()
	m.mu.Unlock()
	log.Printf("helperbot: started as %q", m.Name())
	return nil
}

func (m *Manager) stop() {
	m.mu.Lock()
	cancel := m.cancel
	m.bot, m.client, m.cancel = nil, nil, nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		log.Printf("helperbot: stopped")
	}
}

func (m *Manager) Bot() *Bot { m.mu.Lock(); defer m.mu.Unlock(); return m.bot }

// Status for the admin panel.
func (m *Manager) Status() map[string]any {
	b := m.Bot()
	out := map[string]any{"running": b != nil}
	if b != nil {
		out["status"] = b.Status()
	}
	return out
}
