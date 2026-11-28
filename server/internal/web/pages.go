package web

import (
	"html/template"
	"net/http"
	"net/url"
	"os"
	"time"

	"decibel/internal/app"
	"decibel/internal/ident"
)

func fileModTime(f *os.File) time.Time {
	if st, err := f.Stat(); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

// Label is the public, generated "server label" shown before joining.
func Label(a *app.App, opt Options) map[string]any {
	c := a.C()
	reach := opt.Reachability
	if reach == "" {
		reach = "direct"
	}
	tlsKind := "none" // what a client needs: "ca" works in browsers, "self" only in the desktop app
	switch opt.TLS {
	case "files", "tailscale":
		tlsKind = "ca"
	case "self":
		tlsKind = "self"
	}
	return map[string]any{
		"tls": tlsKind, "name": c.Server.Name, "description": c.Server.Description, "icon": c.Server.Icon, "fingerprint": a.FP, "rules": c.Join.Rules,
		"join": map[string]any{"invite_only": c.Join.InviteOnly, "password": c.Join.PasswordHash != "",
			"pow_bits": c.Join.PowBits, "require_rules": c.Join.RequireRules},
		"retention_days": c.Retention.MessageDays, "host_can_read": true,
		"voice": c.Voice.Enabled && a.Voice != nil, "host_can_listen": c.Voice.Enabled && a.Voice != nil, "screen_share": c.Voice.Enabled && a.Voice != nil && c.Voice.ScreenShare, "logs_ips": c.Label.LogsIPs,
		"mod_log_public": c.Label.ModLogPublic, "e2ee_dms": c.DM.Mailboxes, "dm_mailboxes": c.DM.Mailboxes, "bots": []string{}, "plugins": []string{},
		"upload_max_mb": c.Limits.UploadMaxMB, "link_previews": c.Chat.LinkPreviews, "keeps_edit_history": c.Chat.KeepEditHistory, "reachability": reach, "version": 1,
		"claimable": !a.Store.HasOwner(), "moved_to": c.Server.MovedTo,
	}
}

var setupTmpl = template.Must(template.New("setup").Parse(`<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Decibel setup</title>
<style>body{font:16px/1.5 system-ui,sans-serif;background:#15161a;color:#e6e6ea;max-width:640px;margin:48px auto;padding:0 16px}
code,.fp{font-family:ui-monospace,monospace;background:#22242b;padding:2px 6px;border-radius:4px}
a.btn{display:inline-block;background:#6c7cff;color:#fff;padding:10px 16px;border-radius:8px;text-decoration:none;margin:8px 8px 0 0}
a.btn.alt{background:#2a2c36}
.muted{color:#9a9aa5}.reach{border:1px solid #2a2c36;border-radius:8px;padding:12px 14px;margin-top:24px}.reach h2{font-size:17px;margin:0 0 6px}.ok{color:#8fd1b0}.bad{color:#ff7a8a}.maybe{color:#f3d67a}</style></head><body>
{{if .Code}}<h1>Set up {{.Name}}</h1>
<p>Nobody owns this server yet. The first account that joins with this setup code becomes the owner.</p>
<p>Setup code: <code>{{.Code}}</code></p>
<p>Server fingerprint: <span class="fp">{{.FP}}</span></p>
<p><a class="btn" href="{{.DeepLink}}">Claim it in the Decibel app</a>
<a class="btn alt" href="{{.WebLink}}">Claim it in the local web client</a></p>
<p class="muted">The local web client is <code>decibel client</code> on your own computer (http://127.0.0.1:5420). Your account is created and kept on your device, never on this server.<br>Or paste this link into Decibel:<br><code>{{.Link}}</code></p>
{{else}}<h1>{{.Name}}</h1><p>This server already has an owner. Ask them for an invite.</p>{{end}}
{{with .Reach}}<div class="reach"><h2>Reachable from the internet: <span class="{{$.ReachClass}}">{{$.ReachWord}}</span></h2>
{{range .Checks}}<div class="muted">{{.Name}}: {{.Result}}</div>{{end}}
{{range .Fix}}<p>{{.}}</p>{{end}}</div>{{end}}
</body></html>`))

var reachWords = map[string][2]string{
	"yes": {"Yes", "ok"}, "probably": {"Probably", "maybe"}, "no": {"No", "bad"},
	"tailscale": {"Through Tailscale", "ok"}, "checking": {"Checking… (reload in a few seconds)", "maybe"},
}

func setupPage(a *app.App, opt Options, w http.ResponseWriter, r *http.Request) {
	code := a.Guard.EnsureSetupCode()
	if code != "" && !opt.Dev && !trustedNet(r) {
		http.Error(w, "setup is only available from this machine or your Tailscale network", http.StatusForbidden)
		return
	}
	link := SetupLink(a, code)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	data := map[string]any{}
	if opt.Dev || trustedNet(r) { // router details and the test connection are for the host only
		rep := a.Reach(r.Context())
		data = map[string]any{"Reach": rep, "ReachWord": reachWords[rep.Verdict][0], "ReachClass": reachWords[rep.Verdict][1]}
	}
	for k, v := range map[string]any{
		"Name": a.C().Server.Name, "Code": code, "FP": ident.FormatFingerprint(a.FP),
		"Link": link, "DeepLink": template.URL(link), "WebLink": template.URL(LocalClientURL + "/?invite=" + url.QueryEscape(link))} {
		data[k] = v
	}
	setupTmpl.Execute(w, data)
}

// LocalClientURL is where `decibel client` serves the web client on the user's own device.
const LocalClientURL = "http://127.0.0.1:5420"

var infoTmpl = template.Must(template.New("info").Parse(`<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Name}}</title>
<style>body{font:16px/1.5 system-ui,sans-serif;background:#15161a;color:#e6e6ea;max-width:620px;margin:48px auto;padding:0 16px}
code{font-family:ui-monospace,monospace;background:#22242b;padding:2px 6px;border-radius:4px}.muted{color:#9a9aa5}</style></head><body>
<h1>{{.Name}}</h1><p>This is a Decibel server. You don't use it in this browser tab: open it in your Decibel app on your own device and join with an invite link from the host.</p>
<p class="muted">Server fingerprint: <code>{{.FP}}</code></p></body></html>`))

func infoPage(a *app.App, w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	infoTmpl.Execute(w, map[string]any{"Name": a.C().Server.Name, "FP": ident.FormatFingerprint(a.FP)})
}

// SetupLink is an owner-claim link: a decibel:// invite carrying the setup code.
func SetupLink(a *app.App, code string) string {
	if code == "" {
		return ""
	}
	return a.InviteLink("") + "&s=" + code
}

func debugPage(a *app.App, opt Options, w http.ResponseWriter, r *http.Request) {
	s := a.Hub.SessionByToken(r.URL.Query().Get("token"))
	if !opt.Dev && (s == nil || !a.Store.IsOwner(s.Key())) {
		http.Error(w, "owner session token required", http.StatusForbidden)
		return
	}
	sessions := []map[string]any{}
	for _, x := range a.Hub.Sessions() {
		sessions = append(sessions, map[string]any{"token": ident.AccountToken(x.Key()), "recent": x.RecentFrames()})
	}
	var dbSize int64
	if st, err := os.Stat(a.C().Server.DataDir + "/decibel.db"); err == nil {
		dbSize = st.Size()
	}
	writeJSON(w, 200, map[string]any{"sessions": sessions, "rate_buckets": a.Limiter.Snapshot(),
		"files_bytes": a.Store.FilesTotal(), "db_bytes": dbSize, "fingerprint": a.FP, "raid": a.Store.Meta("raid") == "1"})
}
