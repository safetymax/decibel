package main

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"decibel/internal/backup"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"decibel/internal/admin"
	"decibel/internal/app"
	"decibel/internal/apps"
	"decibel/internal/config"
	"decibel/internal/directory"
	"decibel/internal/discordimport"
	"decibel/internal/export"
	"decibel/internal/ident"
	"decibel/internal/perm"
	"decibel/internal/helperbot"
	"decibel/internal/musicbot"
	"decibel/internal/portmap"
	"decibel/internal/store"
	"decibel/internal/voice"
	"decibel/internal/web"
)

// Version is set at build time (-ldflags "-X main.Version=0.8.0", see server/VERSION).
var Version = "dev"

//go:embed all:dist
var dist embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == "client" {
		runClient(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "import-discord" {
		runImportDiscord(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "backup" {
		runBackup(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		runRestore(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "export" {
		runExport(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "app-channel" {
		runAppChannel(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "app-items" {
		runAppItems(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "open-panel" {
		runOpenPanel(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "admin-link" {
		runAdminLink(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "directory" {
		runDirectory(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "invite" {
		runInvite(os.Args[2:])
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, logRing))
	waitForOldProcess()
	cfgPath := flag.String("config", "decibel.toml", "config file (created with defaults if missing)")
	dataDir := flag.String("data", "", "data directory (overrides server.data_dir)")
	dev := flag.Bool("dev", false, "development mode: demo data, open debug page, plain HTTP on loopback without certs")
	listen := flag.String("listen", "", "listen address (overrides server.listen)")
	version := flag.Bool("version", false, "print version")
	flag.Parse()
	if *version {
		fmt.Fprintln(stdout, "decibel", Version)
		return
	}
	cfg, err := config.Load(*cfgPath)
	if guiMode {
		guiLog(cfg, err)
	}
	if err != nil {
		log.Fatal(err)
	}
	if *dataDir != "" {
		cfg.Server.DataDir = *dataDir
	}
	if *listen != "" {
		cfg.Server.Listen = *listen
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	key, err := ident.LoadOrCreateServerKey(filepath.Join(cfg.Server.DataDir, "server.key"))
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	a, err := app.New(cfg, *cfgPath, st, key)
	if err != nil {
		log.Fatal(err)
	}
	a.Dev = *dev
	if cfg.Voice.Enabled {
		if err := a.EnableVoice(voice.Options{Listen: cfg.Server.Listen, Loopback: isLoopback(listenHost(cfg.Server.Listen))}); err != nil {
			log.Printf("voice is off: %v", err)
		} else {
			a.Voice.Announce = func() []string {
				ips := append([]string{}, a.C().Voice.Announce...)
				if ip := net.ParseIP(a.C().Server.PublicHost); ip != nil {
					ips = append(ips, ip.String())
				}
				if a.PortMap != nil {
					if st := a.PortMap.Status(); st.ExternalIP != "" {
						ips = append(ips, st.ExternalIP)
					}
				}
				return ips
			}
			defer a.Voice.Close()
		}
	}
	if *dev {
		if err := a.SeedDev(); err != nil {
			log.Fatal(err)
		}
	}
	client, _ := fs.Sub(dist, "dist")
	reach := "direct"
	if cfg.TLS.Mode == "tailscale" {
		reach = "tailscale"
	}
	tlsSource := cfg.TLS.Source(*dev)
	web.Mount(a, client, web.Options{Dev: *dev, Reachability: reach, TLS: tlsSource})
	// Browser admin panel (/admin) + its plain-HTTP listener on this machine only.
	var panel *admin.Panel
	if cfg.Admin.Enabled {
		panel = admin.New(a, Version, logRing, tlsSource)
		panel.Mount(a.Mux())
		stopHealth := make(chan struct{})
		defer close(stopHealth)
		go panel.Health.Run(stopHealth)
		go panel.RunDailyBackups(stopHealth)
		go panel.RunOwnerChecks(stopHealth)
		panel.Restart = restartSelf
		// Tests only: a fake Discord for the 'From Discord' page (never outside --dev).
		if v := os.Getenv("DECIBEL_DISCORD_API"); *dev && v != "" {
			panel.DiscordAPI, panel.DiscordCDN = v+"/api", v+"/cdn"
		}
		if exe, err := os.Executable(); err == nil && !*dev && os.Getenv("DECIBEL_CONTAINER") == "" {
			panel.Exe = exe // in a container the image is updated instead (docker compose pull)
		}
		panel.Container = os.Getenv("DECIBEL_CONTAINER") != ""
		if l := cfg.Admin.LocalListen; l != "" {
			if h := listenHost(l); !isLoopback(h) {
				log.Printf("admin: local_listen %q is not on this machine (127.0.0.1); not serving it", l)
			} else {
				go func() {
					ls := &http.Server{Addr: l, Handler: panel.LocalHandler(), ReadHeaderTimeout: 10 * time.Second}
					if err := ls.ListenAndServe(); err != nil {
						log.Printf("admin: local panel on %s: %v", l, err)
					}
				}()
			}
		}
	}
	go retentionLoop(a)
	// The built-in music bot (admin panel > Music bot); runs while [musicbot] enabled is on.
	music := musicbot.New(a)
	helper := helperbot.New(a)
	if panel != nil {
		panel.Music = music
		panel.Helper = helper
	}

	srv := &http.Server{Addr: cfg.Server.Listen, Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go music.Run(ctx)
	go helper.Run(ctx)
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()

	fmt.Fprintf(stdout, "Decibel %s  \"%s\"\n  fingerprint %s\n", Version, cfg.Server.Name, ident.FormatFingerprint(a.FP))
	if code := a.Guard.EnsureSetupCode(); code != "" {
		fmt.Fprintf(stdout, "  no owner yet. setup code: %s\n  claim link: %s\n  setup page: /setup on this server\n", code, web.SetupLink(a, code))
	}
	if panel != nil && cfg.Admin.LocalListen != "" {
		fmt.Fprintf(stdout, "  admin panel on this computer: run `decibel admin-link` for a sign-in link (http://%s/admin/)\n", cfg.Admin.LocalListen)
	}

	tlsCfg, err := tlsConfig(cfg, tlsSource, key)
	if err != nil {
		log.Fatal(err)
	}
	if h := listenHost(cfg.Server.Listen); cfg.Network.PortMapping && !*dev && tlsSource != "tailscale" && !isLoopback(h) {
		if _, p, err := net.SplitHostPort(cfg.Server.Listen); err == nil {
			if port, err := strconv.Atoi(p); err == nil {
				a.PortMap = portmap.Run(ctx, port)
				fmt.Fprintf(stdout, "  asking the router to open port %d (UPnP / NAT-PMP; turn off with [network] port_mapping = false)\n", port)
			}
		}
	}
	if tlsCfg == nil {
		host, _, _ := net.SplitHostPort(cfg.Server.Listen)
		if !(host == "127.0.0.1" || host == "localhost" || host == "::1") {
			log.Fatal("plain HTTP (--dev without a certificate) is only allowed on 127.0.0.1")
		}
		fmt.Fprintf(stdout, "  dev: http://%s\n", cfg.Server.Listen)
		err = srv.ListenAndServe()
	} else {
		srv.TLSConfig = tlsCfg
		if tlsSource == "self" {
			fmt.Fprintln(stdout, "  certificate: self-signed from the server key (the desktop app trusts it by fingerprint; browsers need a real certificate)")
		}
		fmt.Fprintf(stdout, "  listening on https://%s\n", cfg.Server.Listen)
		err = srv.ListenAndServeTLS("", "")
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	if a.PortMap != nil { // give the router mapping time to be removed (one attempt ≤ 3 s + unmap ≤ 2 s)
		select {
		case <-a.PortMap.Done():
		case <-time.After(6 * time.Second):
		}
	}
}

func isLoopback(h string) bool {
	ip := net.ParseIP(h)
	return h == "localhost" || (ip != nil && ip.IsLoopback())
}

// tlsConfig returns nil for source "none" (plain HTTP, --dev on loopback).
func tlsConfig(cfg *config.Config, source string, key ed25519.PrivateKey) (*tls.Config, error) {
	switch source {
	case "none":
		return nil, nil
	case "self":
		var hosts []string
		for _, h := range []string{cfg.Server.PublicHost, listenHost(cfg.Server.Listen)} {
			if h != "" && h != "0.0.0.0" && h != "::" {
				hosts = append(hosts, h)
			}
		}
		c, err := ident.SelfSignedCert(key, hosts)
		if err != nil {
			return nil, err
		}
		return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{c}}, nil
	}
	certFile, keyFile := cfg.TLS.CertFile, cfg.TLS.KeyFile
	if source == "tailscale" {
		if cfg.Server.PublicHost == "" {
			return nil, fmt.Errorf("tls mode tailscale needs server.public_host (the *.ts.net name)")
		}
		certFile = filepath.Join(cfg.Server.DataDir, "tls.crt")
		keyFile = filepath.Join(cfg.Server.DataDir, "tls.key")
		if err := tailscaleCert(cfg.Server.PublicHost, certFile, keyFile); err != nil {
			return nil, err
		}
		go func() {
			for range time.Tick(24 * time.Hour) {
				if err := tailscaleCert(cfg.Server.PublicHost, certFile, keyFile); err != nil {
					log.Printf("cert renew: %v", err)
				}
			}
		}()
	}
	if certFile == "" || keyFile == "" {
		return nil, nil
	}
	var mu sync.Mutex
	var cached *tls.Certificate
	var loadedAt time.Time
	return &tls.Config{MinVersion: tls.VersionTLS13, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if cached == nil || time.Since(loadedAt) > time.Hour {
			c, err := tls.LoadX509KeyPair(certFile, keyFile)
			if err != nil {
				if cached != nil {
					return cached, nil
				}
				return nil, err
			}
			cached, loadedAt = &c, time.Now()
		}
		return cached, nil
	}}, nil
}

func listenHost(listen string) string {
	h, _, err := net.SplitHostPort(listen)
	if err != nil {
		return ""
	}
	return h
}

func tailscaleCert(host, certFile, keyFile string) error {
	out, err := exec.Command("tailscale", "cert", "--cert-file", certFile, "--key-file", keyFile, host).CombinedOutput()
	if err != nil {
		return fmt.Errorf("tailscale cert failed (%v): %s\nIf this is a permission error, run once: sudo tailscale set --operator=$USER", err, out)
	}
	return nil
}

func retentionLoop(a *app.App) {
	for {
		a.Cleanup()
		time.Sleep(time.Hour)
	}
}

// runClient serves only the web client on this device (default http://127.0.0.1:5420).
// The page and its key storage belong to your machine, and it can join any number of servers.
func runClient(args []string) {
	fl := flag.NewFlagSet("client", flag.ExitOnError)
	listen := fl.String("listen", "127.0.0.1:5420", "address for the local web client (keep it on 127.0.0.1)")
	open := fl.Bool("open", false, "open the client in the default browser")
	fl.Parse(args)
	client, _ := fs.Sub(dist, "dist")
	url := "http://" + *listen
	fmt.Printf("Decibel client %s on %s\n", Version, url)
	if *open {
		go exec.Command("xdg-open", url).Start()
	}
	srv := &http.Server{Addr: *listen, Handler: web.ClientHandler(client), ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

// runInvite: `decibel invite [--uses N] [--hours H]` prints a new invite link. Whoever has a shell on
// the host can already do anything, so this needs no account (handy for setup and test accounts).
// Safe while the server runs (SQLite WAL).
func runInvite(args []string) {
	fl := flag.NewFlagSet("invite", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	uses := fl.Int("uses", 1, "how many people may use it (0 = unlimited)")
	hours := fl.Int("hours", 24, "hours until it expires (0 = never)")
	roleName := fl.String("role", "", "give this role to whoever joins (created if missing; a new role may manage channels and messages, for bots)")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	key, err := ident.LoadOrCreateServerKey(filepath.Join(cfg.Server.DataDir, "server.key"))
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	a, err := app.New(cfg, *cfgPath, st, key)
	if err != nil {
		log.Fatal(err)
	}
	var exp int64
	if *hours > 0 {
		exp = time.Now().Add(time.Duration(*hours) * time.Hour).UnixMilli()
	}
	var roleID *int64
	if *roleName != "" {
		id, err := botRole(st, *roleName)
		if err != nil {
			log.Fatal(err)
		}
		roleID = &id
	}
	code, err := a.Guard.CreateInvite(key.Public().(ed25519.PublicKey), *uses, exp, roleID)
	if err != nil {
		log.Fatal(err)
	}
	st.Audit(key.Public().(ed25519.PublicKey), "invite.create", code, fmt.Sprintf("max_uses=%d (host command line)", *uses))
	fmt.Println(a.InviteLink(code))
}

// botRole finds a role by name or creates it for bots: everyone's rights plus managing channels
// and messages (a bot sets up its own channels and pins its status), placed lowest.
func botRole(st *store.Store, name string) (int64, error) {
	roles, err := st.Roles()
	if err != nil {
		return 0, err
	}
	for _, r := range roles {
		if r.Name == name && r.ID != 0 {
			return r.ID, nil
		}
	}
	id, err := st.CreateRole(name, "#9db7d5", 1)
	if err != nil {
		return 0, err
	}
	return id, st.UpdateRole(store.Role{ID: id, Name: name, Color: "#9db7d5", Position: 1, Perms: perm.EveryoneDefault | perm.MANAGE_CHANNELS | perm.MANAGE_MESSAGES})
}

// runAppItems: `decibel app-items` lists what members added in app channels (bug reports, wishes)
// as JSON lines; `--set ID --status fixed --note "in 0.5.1"` answers one. Safe while the server runs.
func runAppItems(args []string) {
	fl := flag.NewFlagSet("app-items", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	appID := fl.String("app", "devnews", "app id")
	coll := fl.String("coll", "", "collection (empty = all)")
	set := fl.Int64("set", 0, "item id to update")
	status := fl.String("status", "", "new status: seen, planned, working, fixed, done, wontfix, duplicate (empty = new)")
	note := fl.String("note", "", "a short answer shown under the item")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	if *set > 0 {
		ok, err := st.SetAppItemStatus(*set, *status, *note)
		if err != nil || !ok {
			log.Fatalf("could not update item %d: %v", *set, err)
		}
		fmt.Println("updated", *set)
		return
	}
	items, err := st.AppItems(*appID, *coll, 0)
	if err != nil {
		log.Fatal(err)
	}
	names := map[string]string{}
	if ms, err := st.Members(); err == nil {
		for _, m := range ms {
			names[m.Token] = profileName(m.Profile)
		}
	}
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		tok := ident.AccountToken(it.AuthorKey)
		b, _ := json.Marshal(map[string]any{"id": it.ID, "collection": it.Collection, "author": names[tok], "doc": json.RawMessage(it.Doc),
			"status": it.Status, "note": it.Note, "at": time.UnixMilli(it.CreatedAt).Format(time.RFC3339)})
		fmt.Println(string(b))
	}
}

func profileName(doc string) string {
	var p struct {
		Name string `json:"name"`
	}
	json.Unmarshal([]byte(doc), &p)
	return p.Name
}

// runAppChannel: `decibel app-channel --app devnews --name dev-news` adds an app channel at the top
// (once: an existing channel for the app is kept). Members see it after the next restart.
func runAppChannel(args []string) {
	fl := flag.NewFlagSet("app-channel", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	appID := fl.String("app", "", "app id (folder in <data>/apps)")
	name := fl.String("name", "", "channel name")
	topic := fl.String("topic", "", "channel topic")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if apps.New(filepath.Join(cfg.Server.DataDir, "apps")).Get(*appID) == nil {
		log.Fatalf("app %q is not installed in %s", *appID, filepath.Join(cfg.Server.DataDir, "apps"))
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	chs, _ := st.Channels()
	for _, c := range chs {
		if c.Kind == "app" && c.App == *appID {
			fmt.Println("already there:", c.Name)
			return
		}
	}
	if *name == "" {
		*name = *appID
	}
	id, err := st.CreateChannel(store.Channel{Kind: "app", App: *appID, Name: *name, Topic: *topic, Position: -1})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("created channel", id, *name)
}

// runExport: `decibel export --out ./archive` writes all channel history as JSON per channel and
// an index.html to read it. Safe while the server runs (SQLite WAL, read only).
func runExport(args []string) {
	fl := flag.NewFlagSet("export", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	out := fl.String("out", "decibel-export-"+time.Now().Format("2006-01-02"), "folder to write into")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	n, err := export.Run(st, cfg.Server.Name, *out)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("exported %d messages to %s (open index.html)\n", n, *out)
}

// runBackup: `decibel backup [--out file]` writes everything needed to move this server to another
// computer (backup.Create). Safe while the server runs.
func runBackup(args []string) {
	fl := flag.NewFlagSet("backup", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	out := fl.String("out", "decibel-backup-"+time.Now().Format("20060102-150405")+".zip", "file to write")
	dataDir := fl.String("data", "", "data folder (default: data_dir from the config)")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if *dataDir != "" {
		cfg.Server.DataDir = *dataDir
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		log.Fatal(err)
	}
	n, err := backup.Create(st.DB, *cfgPath, cfg.Server.DataDir, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(*out)
		log.Fatal(err)
	}
	fmt.Printf("backup with %d files written to %s\nIt contains the server key: keep it private.\nOn the new computer: decibel restore %s --into <folder>, then start the server there.\n", n, *out, filepath.Base(*out))
}

// runRestore: `decibel restore <backup.zip> --into <folder> [--force]` (CLI or admin panel backups).
func runRestore(args []string) {
	fl := flag.NewFlagSet("restore", flag.ExitOnError)
	into := fl.String("into", ".", "folder for decibel.toml and data/")
	force := fl.Bool("force", false, "overwrite a server that is already in that folder")
	var file string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		file, args = args[0], args[1:]
	}
	fl.Parse(args)
	if file == "" {
		file = fl.Arg(0)
	}
	if file == "" {
		log.Fatal("usage: decibel restore <backup.zip> --into <folder>")
	}
	n, err := backup.Restore(file, *into, *force)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(*into, "data", "server.key")); err != nil {
		fmt.Println("WARNING: this backup has no server key. The server gets a new fingerprint and members see a trust warning when they connect.")
	}
	fmt.Printf("restored %d files into %s. Start the server there (cd %s && decibel); members keep the same fingerprint.\nIf the address changed, set moved_to on the old server so apps follow (see the hosting guide).\n", n, *into, *into)
}

var logRing = admin.NewLogRing(2000)

// restartSelf starts the server again with the same arguments (admin panel: Restart, Update).
// Unix: replaces this process (same PID, so systemd keeps tracking it). Windows: starts a new copy
// that waits until this one has exited (and freed the port), then exits.
func restartSelf() {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("restart: %v", err)
		return
	}
	log.Printf("restarting (admin panel)")
	if runtime.GOOS == "windows" {
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.Env = append(os.Environ(), "DECIBEL_WAIT_PID="+strconv.Itoa(os.Getpid()))
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			log.Printf("restart: %v", err)
			return
		}
		os.Exit(0)
	}
	if err := syscallExec(exe, os.Args, os.Environ()); err != nil {
		log.Printf("restart: %v", err)
	}
}

// waitForOldProcess: a restarted copy on Windows waits for the old one to exit first.
func waitForOldProcess() {
	pid, _ := strconv.Atoi(os.Getenv("DECIBEL_WAIT_PID"))
	if pid <= 0 {
		return
	}
	os.Unsetenv("DECIBEL_WAIT_PID")
	if p, err := os.FindProcess(pid); err == nil && runtime.GOOS == "windows" {
		done := make(chan struct{})
		go func() { p.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
	}
}

// stdout: the server's own messages also go to the admin panel's Logs page.
var stdout io.Writer = io.MultiWriter(os.Stdout, logRing)

// guiLog: the Windows background build has no console; its messages go to data/server.log.
func guiLog(cfg *config.Config, cfgErr error) {
	dir := "."
	if cfg != nil {
		dir = cfg.Server.DataDir
	}
	os.MkdirAll(dir, 0o700)
	f, err := os.OpenFile(filepath.Join(dir, "server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	if st, err := f.Stat(); err == nil && st.Size() > 20<<20 { // keep it small: start over at 20 MB
		f.Truncate(0)
	}
	stdout = io.MultiWriter(f, logRing)
	log.SetOutput(stdout)
}

// runOpenPanel (the "Decibel Server" shortcut): start the server if it isn't running, then open a
// sign-in link to the admin panel in the browser.
func runOpenPanel(args []string) {
	fl := flag.NewFlagSet("open-panel", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	l := cfg.Admin.LocalListen
	if l == "" {
		l = "127.0.0.1:7701"
	}
	up := func() bool {
		c := http.Client{Timeout: time.Second}
		r, err := c.Get("http://" + l + "/admin/")
		if err == nil {
			r.Body.Close()
		}
		return err == nil
	}
	if !up() {
		exe, _ := os.Executable()
		cmd := exec.Command(exe, "--config", *cfgPath)
		cmd.Dir = filepath.Dir(*cfgPath)
		if err := cmd.Start(); err != nil {
			log.Fatal(err)
		}
		cmd.Process.Release()
		for i := 0; i < 60 && !up(); i++ {
			time.Sleep(250 * time.Millisecond)
		}
	}
	runAdminLink([]string{"--config", *cfgPath, "--open"})
}

// runAdminLink prints (and with --open opens) a one-time sign-in link for the admin panel.
// Works while the server runs (it shares the database).
func runAdminLink(args []string) {
	fl := flag.NewFlagSet("admin-link", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	open := fl.Bool("open", false, "open the link in the browser on this computer")
	dataDir := fl.String("data", "", "data directory (like the server's --data)")
	fl.Parse(args)
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if *dataDir != "" {
		cfg.Server.DataDir = *dataDir
	}
	if err := os.MkdirAll(cfg.Server.DataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	path, err := admin.NewLinkCode(st)
	if err != nil {
		log.Fatal(err)
	}
	base := ""
	if l := cfg.Admin.LocalListen; l != "" {
		base = "http://" + l
	} else {
		host := cfg.Server.PublicHost
		if host == "" {
			host = "127.0.0.1"
		}
		_, port, _ := net.SplitHostPort(cfg.Server.Listen)
		base = "https://" + net.JoinHostPort(host, port)
	}
	link := base + path
	fmt.Printf("Admin panel sign-in link (works once, for 10 minutes, on this computer):\n\n  %s\n\n", link)
	if *open {
		openBrowser(link)
	}
}

func openBrowser(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("Could not open a browser; copy the link above.")
	}
}

// runImportDiscord: `DISCORD_TOKEN=... decibel import-discord --guild ID [--apply]` copies a Discord
// server's channels, roles, role permissions and custom emoji (not messages or members) using the
// host's own bot token. Without --apply it only shows what it would create. Restart afterwards.
func runImportDiscord(args []string) {
	fl := flag.NewFlagSet("import-discord", flag.ExitOnError)
	cfgPath := fl.String("config", "decibel.toml", "config file")
	guild := fl.String("guild", "", "the Discord server's id (Developer mode > right-click the server > Copy Server ID)")
	tokenFile := fl.String("token-file", "", "file with the bot token (or set DISCORD_TOKEN)")
	apply := fl.Bool("apply", false, "really create it (default: only show the plan)")
	history := fl.Bool("history", false, "also copy the message history (needs the bot's Message Content Intent)")
	withFiles := fl.Bool("files", false, "with --history: also copy attached files and pictures")
	fl.Parse(args)
	token := strings.TrimSpace(os.Getenv("DISCORD_TOKEN"))
	if *tokenFile != "" {
		b, err := os.ReadFile(*tokenFile)
		if err != nil {
			log.Fatal(err)
		}
		token = strings.TrimSpace(string(b))
	}
	if *guild == "" || token == "" {
		log.Fatal("needs --guild and a bot token (DISCORD_TOKEN or --token-file). The bot must be in that Discord server.")
	}
	c := &discordimport.Client{Token: token}
	ctx := context.Background()
	g, chs, err := c.Fetch(ctx, *guild)
	if err != nil {
		log.Fatal(err)
	}
	p := discordimport.MakePlan(g, chs)
	fmt.Printf("From %q:\n  %d roles: %s\n  %d channels: %s\n  %d emoji\n", g.Name, len(p.Roles), strings.Join(p.Roles, ", "), len(p.Channels), strings.Join(p.Channels, ", "), len(p.Emoji))
	for _, s := range p.Skipped {
		fmt.Println("  skipped:", s)
	}
	if *history {
		fmt.Println("  With --history the messages come too (oldest first, original times, Discord names). Members are not copied: people join with an invite.")
	} else {
		fmt.Println("  Messages stay behind (add --history to bring them). Members are not copied: people join with an invite.")
	}
	if !*apply {
		fmt.Println("Nothing changed. Run again with --apply to create it.")
		return
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	key, err := ident.LoadOrCreateServerKey(filepath.Join(cfg.Server.DataDir, "server.key"))
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.Server.DataDir, "decibel.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.DB.Close()
	a, err := app.New(cfg, *cfgPath, st, key)
	if err != nil {
		log.Fatal(err)
	}
	chMap, err := c.Apply(ctx, st, a.Files, key.Public().(ed25519.PublicKey), g, chs, func(f string, v ...any) { fmt.Printf("  "+f+"\n", v...) })
	if err != nil {
		log.Fatal(err)
	}
	b, _ := json.Marshal(chMap)
	st.SetMeta("discord_chmap:"+*guild, string(b))
	st.SetMeta("discord_import:"+*guild, time.Now().UTC().Format(time.RFC3339))
	st.Audit(key.Public().(ed25519.PublicKey), "import.discord", g.Name, "host command line")
	if *history {
		opt := discordimport.HistoryOptions{Files: *withFiles, MaxFile: int64(cfg.Limits.UploadMaxMB) << 20, By: key.Public().(ed25519.PublicKey)}
		pr, err := c.History(ctx, st, a.Files, g, chs, chMap, opt, func(p discordimport.Progress) {
			fmt.Printf("\r  history: channel %d of %d (%s), %d messages, %d files   ", p.ChannelsDone, p.Channels, p.Channel, p.Messages, p.Files)
		})
		fmt.Println()
		for _, n := range pr.Notes {
			fmt.Println("  note:", n)
		}
		if pr.EmptyText > 0 {
			fmt.Printf("  %d messages came without text: turn on 'Message Content Intent' for the bot (Developer Portal > Bot) and run again into a fresh server.\n", pr.EmptyText)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println("Done. Restart the server so connected members see the new channels.")
}

// runDirectory: `decibel directory build servers.txt [--name N] [--about A] [--by B] [--out file]`
// builds a community directory file from a list of servers' invite links (one per line). Each server
// must have turned on listing; its signed listing is checked against the fingerprint in the link.
func runDirectory(args []string) {
	if len(args) == 0 || args[0] != "build" {
		fmt.Fprintln(os.Stderr, "usage: decibel directory build servers.txt [--name \"My list\"] [--about \"...\"] [--by \"you\"] [--out directory.json]")
		os.Exit(2)
	}
	fl := flag.NewFlagSet("directory build", flag.ExitOnError)
	name := fl.String("name", "Community directory", "directory name")
	about := fl.String("about", "", "one line about this directory")
	by := fl.String("by", "", "who keeps this list")
	out := fl.String("out", "", "write here instead of stdout")
	rest := args[1:]
	var file string
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		file, rest = rest[0], rest[1:]
	}
	fl.Parse(rest)
	if file == "" && fl.NArg() > 0 {
		file = fl.Arg(0)
	}
	if file == "" {
		fmt.Fprintln(os.Stderr, "give the file with the servers' invite links")
		os.Exit(2)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		log.Fatal(err)
	}
	d, problems := directory.Build(context.Background(), *name, *about, *by, strings.Split(string(b), "\n"))
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "left out:", p)
	}
	j, _ := json.MarshalIndent(d, "", "  ")
	if *out != "" {
		if err := os.WriteFile(*out, append(j, '\n'), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Fprintf(os.Stderr, "%d servers in %s\n", len(d.Entries), *out)
		return
	}
	fmt.Fprintln(stdout, string(j))
}
