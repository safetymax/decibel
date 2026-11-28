//! The server's admin panel in its own app window (UX review H6): no SSH tunnel, no browser warning.
//!
//! The window loads `dbadmin://localhost/admin/` (Windows: `http://dbadmin.localhost/admin/`). Every
//! request from that window goes through Rust to the ONE server the window was opened for, trusted by
//! its fingerprint like all other app traffic. Only `/admin/...` paths pass. The panel's sign-in cookie
//! stays here in memory (never in the webview), backups are saved straight into Downloads, and links
//! to anywhere else open in the system browser. The window gets no app permissions (no capability
//! names it), so a server's panel can't reach the app's commands.

use std::collections::HashMap;
use std::sync::Mutex;

use decibel_net_core::http as nethttp;
use tauri::{Manager, WebviewUrl, WebviewWindowBuilder};

#[derive(Clone, Debug, Default)]
pub struct Target {
    pub host_port: String,
    pub fp: String,
    /// `decibel_admin=<sid>` from the server's Set-Cookie, sent back on every request.
    pub cookie: Option<String>,
    /// Debug (self-test): the last requests as "METHOD path status body_len".
    pub log: Vec<String>,
}

#[derive(Default)]
pub struct AdminWindows(pub Mutex<HashMap<String, Target>>);

const COOKIE: &str = "decibel_admin";

pub fn root() -> &'static str {
    if cfg!(windows) {
        "http://dbadmin.localhost"
    } else {
        "dbadmin://localhost"
    }
}

/// Only the panel's own pages and API, nothing else on the server.
pub fn path_ok(path: &str) -> bool {
    (path == "/admin" || path.starts_with("/admin/")) && !path.contains("..") && !path.contains("//") && !path.contains('\\')
}

/// A host:port the app may open a window for (the same characters dbnet accepts).
pub fn host_port_ok(hp: &str) -> bool {
    !hp.is_empty() && hp.len() <= 300 && hp.contains(':') && hp.bytes().all(|b| b.is_ascii_alphanumeric() || b"-.:[]_".contains(&b))
}

pub fn fp_ok(fp: &str) -> bool {
    fp.len() == 32 && fp.bytes().all(|b| b.is_ascii_hexdigit())
}

/// The sign-in part after `#` (`login=<token>.<expires>.<nonce>.<sig>`): URL-safe characters only.
pub fn fragment_ok(f: &str) -> bool {
    f.len() <= 600 && f.bytes().all(|b| b.is_ascii_alphanumeric() || b"=._-".contains(&b))
}

/// What a Set-Cookie header means for our jar: Some(Some(c)) = keep `c`, Some(None) = forget it,
/// None = not the panel's cookie.
pub fn jar_update(set_cookie: &str) -> Option<Option<String>> {
    let first = set_cookie.split(';').next()?.trim();
    let (name, value) = first.split_once('=')?;
    if name.trim() != COOKIE {
        return None;
    }
    let expired = set_cookie.split(';').skip(1).any(|a| {
        let a = a.trim().to_ascii_lowercase();
        a == "max-age=0" || a.starts_with("max-age=-")
    });
    if value.is_empty() || expired {
        Some(None)
    } else {
        Some(Some(format!("{COOKIE}={}", value.trim())))
    }
}

/// The file name of a download (`Content-Disposition: attachment; filename="x.zip"`).
pub fn attachment_name(cd: &str) -> Option<String> {
    if !cd.trim_start().to_ascii_lowercase().starts_with("attachment") {
        return None;
    }
    let i = cd.find("filename=")?;
    let n = cd[i + 9..].split(';').next()?.trim().trim_matches('"');
    (!n.is_empty()).then(|| n.to_string())
}

pub fn is_admin_label(label: &str) -> bool {
    label.starts_with("admin-")
}

/// Window label per server: one admin window per fingerprint.
pub fn label_for(fp: &str) -> String {
    format!("admin-{}", fp.to_ascii_lowercase())
}

/// Opens (or focuses and signs in again) the admin window for a server.
#[tauri::command]
pub fn open_admin_window(app: tauri::AppHandle, host_port: String, fp: String, fragment: String, title: String) -> Result<(), String> {
    if !host_port_ok(&host_port) || !fp_ok(&fp) || !fragment_ok(&fragment) {
        return Err("bad admin window target".into());
    }
    let label = label_for(&fp);
    {
        let st = app.state::<AdminWindows>();
        let mut m = st.0.lock().unwrap();
        let t = m.entry(label.clone()).or_default();
        if t.host_port != host_port {
            t.cookie = None; // the server moved: sign in afresh
        }
        t.host_port = host_port;
        t.fp = fp;
    }
    let url = format!("{}/admin/#{}", root(), fragment);
    let title = format!("{} - admin panel", title.chars().filter(|c| !c.is_control()).take(60).collect::<String>());
    if let Some(w) = app.get_webview_window(&label) {
        let _ = w.navigate(url.parse::<tauri::Url>().map_err(|e| e.to_string())?);
        let _ = w.set_title(&title);
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
        return Ok(());
    }
    let own = root().to_string();
    let forget = app.clone();
    let lbl = label.clone();
    let w = WebviewWindowBuilder::new(&app, &label, WebviewUrl::CustomProtocol(url.parse::<tauri::Url>().map_err(|e| e.to_string())?))
        .title(title)
        .inner_size(1180.0, 820.0)
        .min_inner_size(420.0, 400.0)
        // Stay on the panel; anything else (docs, Discord, GitHub) opens in the system browser.
        .on_navigation(move |u| {
            let s = u.as_str();
            if s.starts_with(&own) {
                return true;
            }
            if s.starts_with("https://") || s.starts_with("http://") {
                let _ = open::that_detached(s);
            }
            false
        })
        .on_new_window(|u, _| {
            let s = u.as_str();
            if s.starts_with("https://") || s.starts_with("http://") {
                let _ = open::that_detached(s);
            }
            tauri::webview::NewWindowResponse::Deny
        })
        // Downloads are saved by the proxy below; the webview itself never downloads.
        .on_download(|_, _| false)
        .build()
        .map_err(|e| e.to_string())?;
    w.on_window_event(move |e| {
        if let tauri::WindowEvent::Destroyed = e {
            forget.state::<AdminWindows>().0.lock().unwrap().remove(&lbl);
        }
    });
    Ok(())
}

/// Debug (self-test): what the admin window for `fp` did so far.
#[tauri::command]
pub fn admin_window_log(app: tauri::AppHandle, fp: String) -> Vec<String> {
    let st = app.state::<AdminWindows>();
    let m = st.0.lock().unwrap();
    m.get(&label_for(&fp)).map(|t| {
        let mut l = t.log.clone();
        l.push(format!("cookie {}", t.cookie.is_some()));
        l
    }).unwrap_or_default()
}

/// Debug (self-test only): inside the admin window, try the app's IPC and report the outcome as a
/// request to /admin/__ipc_<ok|denied|none> (seen in admin_window_log). Must never be 'ok'.
#[tauri::command]
pub fn admin_window_probe(app: tauri::AppHandle, fp: String) -> Result<(), String> {
    if !crate::selftest_enabled() {
        return Err("self-test only".into());
    }
    let w = app.get_webview_window(&label_for(&fp)).ok_or("no admin window")?;
    w.eval("(async()=>{let r='none';try{const I=window.__TAURI_INTERNALS__;if(I){await I.invoke('selftest_enabled');r='ok'}}catch(e){r='denied'};fetch('/admin/__ipc_'+r).catch(()=>{})})()").map_err(|e| e.to_string())
}

fn plain(status: u16, msg: &str) -> tauri::http::Response<Vec<u8>> {
    tauri::http::Response::builder().status(status).header("content-type", "text/plain; charset=utf-8").body(msg.as_bytes().to_vec()).unwrap()
}

/// The `dbadmin` scheme: requests from an admin window to its server.
pub async fn handle(app: tauri::AppHandle, label: String, req: tauri::http::Request<Vec<u8>>) -> tauri::http::Response<Vec<u8>> {
    let target = app.state::<AdminWindows>().0.lock().unwrap().get(&label).cloned();
    let Some(t) = target else {
        return plain(404, "not an admin window");
    };
    let uri = req.uri();
    let path = uri.path().to_string();
    if !path_ok(&path) {
        return plain(404, "only the admin panel");
    }
    let pq = match uri.query() {
        Some(q) => format!("{path}?{q}"),
        None => path.clone(),
    };
    let mut headers: Vec<(String, String)> = req
        .headers()
        .iter()
        .filter(|(k, _)| matches!(k.as_str(), "content-type" | "x-decibel-admin" | "accept"))
        .filter_map(|(k, v)| Some((k.to_string(), v.to_str().ok()?.to_string())))
        .collect();
    if let Some(c) = &t.cookie {
        headers.push(("cookie".into(), c.clone()));
    }
    let method = req.method().as_str().to_string();
    let body = req.into_body();
    let body_len = body.len();
    let res = nethttp::request(&method, &t.host_port, &t.fp, &pq, headers, body).await;
    let (status, out) = match res {
        Ok(r) => {
            // Keep the sign-in cookie here; the webview never sees it.
            let mut jar = None;
            for (_, v) in r.headers.iter().filter(|(k, _)| k == "set-cookie") {
                if let Some(u) = jar_update(v) {
                    jar = Some(u);
                }
            }
            let download = r.headers.iter().find(|(k, _)| k == "content-disposition").and_then(|(_, v)| attachment_name(v));
            let resp = if let (Some(name), 200) = (download, r.status) {
                // A backup: straight into Downloads; the panel shows where it went.
                match save_download(&app, &name, &r.body) {
                    Ok(p) => tauri::http::Response::builder().status(200).header("content-type", "application/json").body(serde_json::json!({ "saved": p }).to_string().into_bytes()).unwrap(),
                    Err(e) => plain(500, &format!("could not save: {e}")),
                }
            } else {
                let mut b = tauri::http::Response::builder().status(r.status);
                for (k, v) in r.headers.iter().filter(|(k, _)| matches!(k.as_str(), "content-type" | "cache-control" | "content-security-policy" | "x-content-type-options" | "referrer-policy")) {
                    b = b.header(k, v);
                }
                // Our own rules on top of the server's: the panel talks only to itself and is never framed.
                b = b.header("content-security-policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'");
                b.body(r.body).unwrap()
            };
            if let Some(u) = jar {
                if let Some(t) = app.state::<AdminWindows>().0.lock().unwrap().get_mut(&label) {
                    t.cookie = u;
                }
            }
            (r.status, resp)
        }
        Err(nethttp::HttpError::FpMismatch(seen)) => (502, plain(502, &format!("This server shows another key now ({seen}). Decibel did not connect. Check with the host before you trust it again."))),
        Err(nethttp::HttpError::Other(e)) => (502, plain(502, &format!("Can't reach the server: {e}"))),
    };
    if let Some(t) = app.state::<AdminWindows>().0.lock().unwrap().get_mut(&label) {
        t.log.push(format!("{method} {path} {status} {body_len}"));
        if t.log.len() > 50 {
            t.log.remove(0);
        }
    }
    out
}

fn save_download(app: &tauri::AppHandle, name: &str, body: &[u8]) -> Result<String, String> {
    let dir = app.path().download_dir().map_err(|e| e.to_string())?;
    let path = crate::unique_path(&dir, &crate::safe_file_name(name));
    std::fs::write(&path, body).map_err(|e| e.to_string())?;
    crate::mark_from_internet(&path);
    Ok(path.to_string_lossy().into_owned())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_admin_paths() {
        assert!(path_ok("/admin/"));
        assert!(path_ok("/admin/api/overview"));
        assert!(path_ok("/admin/moth/asleep.svg"));
        assert!(!path_ok("/"));
        assert!(!path_ok("/api/label"));
        assert!(!path_ok("/f/abc"));
        assert!(!path_ok("/administrator"));
        assert!(!path_ok("/admin/../api/x"));
        assert!(!path_ok("/admin//x"));
        assert!(!path_ok("/admin\\x"));
    }

    #[test]
    fn targets_checked() {
        assert!(host_port_ok("friends.example.org:7700"));
        assert!(host_port_ok("[::1]:7700"));
        assert!(!host_port_ok("evil.org/x:7700"));
        assert!(!host_port_ok("a@b:1"));
        assert!(!host_port_ok("noport"));
        assert!(fp_ok(&"A".repeat(32)));
        assert!(!fp_ok(&"A".repeat(31)));
        assert!(!fp_ok(&"G".repeat(32)));
        assert!(fragment_ok("login=db1-abc.1795858000000.0011ff.sig_-x"));
        assert!(!fragment_ok("login=x\"><script>"));
        assert!(!fragment_ok("a b"));
    }

    #[test]
    fn cookie_jar() {
        assert_eq!(jar_update("decibel_admin=abc123; Path=/admin/; HttpOnly; SameSite=Strict"), Some(Some("decibel_admin=abc123".into())));
        assert_eq!(jar_update("decibel_admin=; Path=/admin/; Max-Age=0"), Some(None));
        assert_eq!(jar_update("decibel_admin=x; Path=/admin/; Max-Age=-1"), Some(None));
        assert_eq!(jar_update("other=1; Path=/"), None);
    }

    #[test]
    fn downloads() {
        assert_eq!(attachment_name(r#"attachment; filename="decibel-backup-2026.zip""#), Some("decibel-backup-2026.zip".into()));
        assert_eq!(attachment_name("inline"), None);
        assert_eq!(attachment_name("attachment"), None);
    }

    #[test]
    fn admin_labels() {
        assert!(is_admin_label(&label_for(&"A".repeat(32))));
        assert!(!is_admin_label("main"));
        assert!(!is_admin_label("overlay"));
    }

    #[test]
    fn one_window_per_server() {
        assert_eq!(label_for("ABCDEF0123456789ABCDEF0123456789"), "admin-abcdef0123456789abcdef0123456789");
    }
}
