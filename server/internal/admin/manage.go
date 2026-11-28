package admin

import (
	"decibel/internal/backup"
	"errors"

	"decibel/internal/proto"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// ---- Storage ----

func (p *Panel) storage(w http.ResponseWriter, r *http.Request, _ session) {
	c := p.A.C()
	dir := c.Server.DataDir
	var dbBytes int64
	for _, f := range []string{"decibel.db", "decibel.db-wal", "decibel.db-shm"} {
		if st, err := os.Stat(filepath.Join(dir, f)); err == nil {
			dbBytes += st.Size()
		}
	}
	total := dirSize(dir)
	files := p.A.Store.FilesTotal()
	blobs := dirSize(p.A.BlobDir())
	backups := dirSize(filepath.Join(dir, "backups"))
	_, sys := p.Health.Series(false)
	writeJSON(w, 200, map[string]any{
		"db": dbBytes, "files": files, "dm_blobs": blobs, "backups": backups, "other": max(0, total-dbBytes-files-blobs-backups), "total": total,
		"disk_free": sys.DiskFreeB, "disk_total": sys.DiskTotalB, "data_dir": absPath(dir),
		"message_days": c.Retention.MessageDays, "dm_keep_days": c.DM.KeepDays, "upload_max_mb": c.Limits.UploadMaxMB, "storage_quota_gb": c.Limits.StorageQuotaGB,
	})
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func (p *Panel) storageSet(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		MessageDays *int `json:"message_days"`
		DMKeepDays  *int `json:"dm_keep_days"`
		UploadMaxMB *int `json:"upload_max_mb"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	patch := map[string]any{}
	if req.MessageDays != nil {
		patch["retention"] = map[string]any{"message_days": *req.MessageDays}
	}
	if req.DMKeepDays != nil {
		patch["dm"] = map[string]any{"keep_days": *req.DMKeepDays}
	}
	if req.UploadMaxMB != nil {
		patch["limits"] = map[string]any{"upload_max_mb": *req.UploadMaxMB}
	}
	if _, err := p.A.PatchConfig(p.actor(s), p.owner(s), patch, nil); err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) cleanup(w http.ResponseWriter, r *http.Request, s session) {
	done := p.A.Cleanup()
	p.A.Store.Audit(p.actor(s), "storage.cleanup", "", "admin panel")
	writeJSON(w, 200, map[string]any{"done": done})
}

// ---- Backups ----

var backupName = regexp.MustCompile(`^decibel-backup-\d{8}-\d{6}\.zip$`)

func (p *Panel) backupDir() string { return filepath.Join(p.A.C().Server.DataDir, "backups") }

// MakeBackup writes a zip with a consistent copy of the database, the uploaded files, DM
// attachments, installed apps, decibel.toml and the server key. Returns the file name.
func (p *Panel) MakeBackup() (string, error) {
	p.backupMu.Lock()
	defer p.backupMu.Unlock()
	dir := p.backupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := "decibel-backup-" + time.Now().Format("20060102-150405") + ".zip"
	part := filepath.Join(dir, "."+name+".part")
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	// same zip as `decibel backup`; `decibel restore` reads it (internal/backup)
	if _, err := backup.Create(p.A.Store.DB, p.A.CfgPath, p.A.C().Server.DataDir, f); err != nil {
		f.Close()
		os.Remove(part)
		return "", err
	}
	f.Close()
	if err := os.Rename(part, filepath.Join(dir, name)); err != nil {
		return "", err
	}
	p.pruneBackups()
	return name, nil
}

type backupInfo struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   int64  `json:"at"`
}

func (p *Panel) listBackups() []backupInfo {
	out := []backupInfo{}
	ents, _ := os.ReadDir(p.backupDir())
	for _, e := range ents {
		if !backupName.MatchString(e.Name()) {
			continue
		}
		if i, err := e.Info(); err == nil {
			out = append(out, backupInfo{e.Name(), i.Size(), i.ModTime().UnixMilli()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

func (p *Panel) pruneBackups() {
	keep := p.A.C().Admin.BackupKeep
	if keep <= 0 {
		return
	}
	for i, b := range p.listBackups() {
		if i >= keep {
			os.Remove(filepath.Join(p.backupDir(), b.Name))
		}
	}
}

// RunDailyBackups makes one backup a day (if turned on), checking every hour.
func (p *Panel) RunDailyBackups(stop <-chan struct{}) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if p.A.C().Admin.DailyBackup {
			bs := p.listBackups()
			if len(bs) == 0 || time.Since(time.UnixMilli(bs[0].At)) > 23*time.Hour {
				if n, err := p.MakeBackup(); err != nil {
					fmt.Fprintf(p.logOut(), "backup: failed: %v\n", err)
					p.A.SetOwnerNotice("backup", "warn", "Today's automatic backup didn't work ("+err.Error()+"). Your data is fine, but there is no fresh copy.", "backups")
				} else {
					fmt.Fprintf(p.logOut(), "backup: made %s\n", n)
					p.A.SetOwnerNotice("backup", "", "", "")
				}
			}
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

func (p *Panel) logOut() io.Writer {
	if p.Logs != nil {
		return io.MultiWriter(os.Stderr, p.Logs)
	}
	return os.Stderr
}

func (p *Panel) backups(w http.ResponseWriter, r *http.Request, _ session) {
	c := p.A.C()
	writeJSON(w, 200, map[string]any{"backups": p.listBackups(), "daily": c.Admin.DailyBackup, "keep": c.Admin.BackupKeep, "dir": absPath(p.backupDir())})
}

func (p *Panel) backupCreate(w http.ResponseWriter, r *http.Request, s session) {
	name, err := p.MakeBackup()
	if err != nil {
		jsonErr(w, 500, "The backup failed: "+err.Error())
		return
	}
	p.A.Store.Audit(p.actor(s), "backup.create", name, "admin panel")
	writeJSON(w, 200, map[string]any{"name": name})
}

func (p *Panel) backupDownload(w http.ResponseWriter, r *http.Request, s session) {
	name := r.URL.Query().Get("name")
	if !backupName.MatchString(name) {
		jsonErr(w, 400, "bad name")
		return
	}
	f, err := os.Open(filepath.Join(p.backupDir(), name))
	if err != nil {
		jsonErr(w, 404, "no such backup")
		return
	}
	defer f.Close()
	p.A.Store.Audit(p.actor(s), "backup.download", name, "admin panel")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	io.Copy(w, f)
}

func (p *Panel) backupDelete(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil || !backupName.MatchString(req.Name) {
		jsonErr(w, 400, "bad name")
		return
	}
	os.Remove(filepath.Join(p.backupDir(), req.Name))
	p.A.Store.Audit(p.actor(s), "backup.delete", req.Name, "admin panel")
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (p *Panel) backupSettings(w http.ResponseWriter, r *http.Request, s session) {
	var req struct {
		Daily *bool `json:"daily"`
		Keep  *int  `json:"keep"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	a := map[string]any{}
	if req.Daily != nil {
		a["daily_backup"] = *req.Daily
	}
	if req.Keep != nil {
		a["backup_keep"] = *req.Keep
	}
	if _, err := p.A.PatchConfig(p.actor(s), p.owner(s), map[string]any{"admin": a}, nil); err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---- Settings (hosting side) ----

func (p *Panel) settings(w http.ResponseWriter, r *http.Request, s session) {
	c := p.A.C()
	writeJSON(w, 200, map[string]any{
		"name": c.Server.Name, "description": c.Server.Description, "public_host": c.Server.PublicHost, "listen": c.Server.Listen,
		"voice": c.Voice.Enabled, "screen_share": c.Voice.ScreenShare, "port_mapping": c.Network.PortMapping, "serve_web_client": c.Server.ServeWebClient,
		"tls_mode": c.TLS.Mode, "owner": p.owner(s), "moved_to": c.Server.MovedTo,
	})
}

var movedRE = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}:[0-9]{1,5}$|^\[[0-9a-fA-F:]+\]:[0-9]{1,5}$`)

// Keys that only take effect after a restart.
var restartKeys = map[string]bool{"listen": true, "public_host": true, "voice": true, "port_mapping": true, "serve_web_client": true, "tls_mode": true}

func (p *Panel) settingsSet(w http.ResponseWriter, r *http.Request, s session) {
	var req map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	patch := map[string]any{}
	sub := func(k string) map[string]any {
		if m, ok := patch[k].(map[string]any); ok {
			return m
		}
		m := map[string]any{}
		patch[k] = m
		return m
	}
	restart := false
	for k, v := range req {
		switch k {
		case "name", "description", "public_host", "listen", "serve_web_client":
			sub("server")[k] = v
		case "moved_to":
			// owner only: this sends every member's app to another address (which must show the same fingerprint)
			mv, _ := v.(string)
			if !p.owner(s) {
				jsonErr(w, 403, "Only the owner can move the server.")
				return
			}
			if mv != "" && !movedRE.MatchString(mv) {
				jsonErr(w, 400, "Enter the new address as host:port, for example friends.example.org:7700.")
				return
			}
			sub("server")[k] = mv
		case "voice":
			sub("voice")["enabled"] = v
		case "screen_share":
			sub("voice")["screen_share"] = v
		case "port_mapping":
			sub("network")["port_mapping"] = v
		case "tls_mode":
			sub("tls")["mode"] = v
		default:
			jsonErr(w, 400, "unknown setting "+k)
			return
		}
		restart = restart || restartKeys[k]
	}
	if _, err := p.A.PatchConfig(p.actor(s), p.owner(s), patch, nil); err != nil {
		jsonErr(w, 400, errText(err))
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "restart": restart})
}

func (p *Panel) restart(w http.ResponseWriter, r *http.Request, s session) {
	if p.Restart == nil {
		jsonErr(w, 501, "This server can't restart itself. Restart it the way you started it.")
		return
	}
	p.A.Store.Audit(p.actor(s), "server.restart", "", "admin panel")
	writeJSON(w, 200, map[string]any{"ok": true})
	go func() {
		time.Sleep(300 * time.Millisecond)
		p.Restart()
	}()
}

// owner: link-code sessions come from the server computer itself, so they count as the owner.
func (p *Panel) owner(s session) bool { return s.key == nil || p.A.Store.IsOwner(s.key) }

func errText(err error) string {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe.Msg
	}
	return err.Error()
}

// RunOwnerChecks looks at the disk every 10 minutes and tells the owners (in the app) when it runs low.
func (p *Panel) RunOwnerChecks(stop <-chan struct{}) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		p.CheckDisk()
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// CheckDisk sets or clears the "disk" owner notice (also used by tests).
func (p *Panel) CheckDisk() {
	_, sys := p.Health.Series(false)
	level, text, where := diskNotice(sys.DiskFreeB, sys.DiskTotalB)
	p.A.SetOwnerNotice("disk", level, text, where)
}

// diskNotice: under 2 GB or 5 % free is worth a word.
func diskNotice(free, total uint64) (level, text, where string) {
	if total == 0 {
		return "", "", ""
	}
	if free < 2<<30 || free*20 < total {
		return "warn", fmt.Sprintf("The disk of the computer this server runs on is almost full: %.1f GB left. When it fills up, messages and files can't be saved. Old files can be cleaned up under Storage.", float64(free)/(1<<30)), "storage"
	}
	return "", "", ""
}
