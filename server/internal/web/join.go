package web

import (
	"html/template"
	"net/http"
	"regexp"
	"strings"

	"decibel/internal/app"
	"decibel/internal/ident"
)

// Invite landing page: https://host:port/join/<code> opened in a normal browser (shared in another
// chat app, an email, a text). Decibel still runs on the visitor's own device; this page only
// explains it in plain words, offers the download, and hands the invite to the app.

const releasesPage = "https://github.com/safetymax/decibel-releases/releases/latest"

var codeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{4,64}$`)

func joinPage(a *app.App, w http.ResponseWriter, r *http.Request) {
	code := strings.Trim(strings.TrimPrefix(r.URL.Path, "/join/"), "/")
	if !codeRE.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	usable := a.Store.InviteUsable(code)
	c := a.C()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	icon := ""
	if c.Server.Icon != "" {
		icon = "/f/" + c.Server.Icon
	}
	joinTmpl.Execute(w, map[string]any{
		"Name": c.Server.Name, "Desc": c.Server.Description, "Icon": icon, "OK": usable,
		"Link": template.URL(a.InviteLink(code)), // built here from our own address + a checked code: safe for href
		"FP":   ident.FormatFingerprint(a.FP), "Releases": releasesPage,
	})
}

var joinTmpl = template.Must(template.New("join").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1"><title>Join {{.Name}} on Decibel</title>
<style>
:root{--bg:#15131c;--card:#1e1b27;--line:#322d3e;--text:#ece8f4;--muted:#a59fb4;--accent:#ff8f7e;--accent-text:#1a1220;--ok:#8fd19e}
@media (prefers-color-scheme:light){:root{--bg:#f4f1fa;--card:#fff;--line:#e2dcec;--text:#221d2c;--muted:#6b6478;--accent:#c2185b;--accent-text:#fff;--ok:#2e7d4f}}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:16px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif}
main{max-width:560px;margin:0 auto;padding:40px 16px}
.card{background:var(--card);border:1px solid var(--line);border-radius:16px;padding:24px}
.head{display:flex;gap:14px;align-items:center}.icon{width:64px;height:64px;border-radius:20px 20px 20px 6px;object-fit:cover;background:var(--line)}
h1{margin:0;font-size:1.6rem;line-height:1.2}.muted{color:var(--muted)}.small{font-size:.875rem}
ol{padding-left:22px;margin:18px 0 0}li{margin:0 0 16px}li b{display:block}
.btn{display:inline-block;margin-top:6px;padding:10px 16px;border-radius:10px;background:var(--accent);color:var(--accent-text);text-decoration:none;font-weight:600;border:0;font:inherit;cursor:pointer}
.btn.ghost{background:transparent;color:var(--text);border:1px solid var(--line)}
code{font-family:ui-monospace,monospace;font-size:.8rem;word-break:break-all;background:var(--bg);padding:2px 6px;border-radius:6px}
.why{margin-top:18px;padding-top:14px;border-top:1px solid var(--line)}
summary{cursor:pointer}details p{margin:8px 0 0}
</style></head><body><main><div class="card">
<div class="head">{{if .Icon}}<img class="icon" src="{{.Icon}}" alt="">{{end}}<div><div class="muted small">You're invited to</div><h1>{{.Name}}</h1></div></div>
{{if .Desc}}<p>{{.Desc}}</p>{{end}}
{{if .OK}}
<p class="muted">{{.Name}} uses <b>Decibel</b>, a free chat and voice app for friend groups. It runs on your own computer: no account with a company, no phone number, no ID check.</p>
<ol>
<li><b>Get Decibel</b><span class="muted small" id="os">For Windows and Linux.</span><br><a class="btn" href="{{.Releases}}" rel="noopener noreferrer">Download Decibel</a></li>
<li><b>Open this invite in Decibel</b><span class="muted small">Already installed? This button opens the app and asks you to join.</span><br><a class="btn" href="{{.Link}}">Open in Decibel</a>
 <button class="btn ghost" id="copy" type="button">Copy invite</button><br>
 <span class="muted small">Or paste the invite in Decibel: <b style="display:inline">+</b> (Join a server).</span></li>
</ol>
<p class="why muted small">Check: the app will show this server's fingerprint <code>{{.FP}}</code>. If it shows a different one, don't join.</p>
<details class="why"><summary><b>Coming from Discord?</b></summary>
<p class="muted small">It feels familiar: servers, text and voice channels, roles, threads, screen sharing, DMs. The differences: a person you know runs this server, not a company; your account is a key on your device (no email; make a backup in the app); everything is free, there is nothing like Nitro; direct messages are end-to-end encrypted. In the app, Home &gt; Coming from Discord explains the rest in two minutes.</p>
</details>
{{else}}
<p>This invite has expired or was used up. Ask whoever sent it for a new one.</p>
{{end}}
</div></main>
<script>
(function(){var ua=navigator.userAgent,o=document.getElementById('os');
if(o){if(/Windows/.test(ua))o.textContent='Pick the file ending in "-setup.exe" (Windows).';else if(/Linux/.test(ua)&&!/Android/.test(ua))o.textContent='Pick the ".AppImage" or ".deb" file (Linux).';else if(/Mac|iPhone|iPad|Android/.test(ua))o.textContent='Decibel runs on Windows and Linux for now; the phone and Mac versions are on the way.'}
{{if .OK}}var b=document.getElementById('copy');if(b)b.onclick=function(){navigator.clipboard&&navigator.clipboard.writeText({{.Link}}).then(function(){b.textContent='Copied'})}{{end}}})()
</script></body></html>`))
