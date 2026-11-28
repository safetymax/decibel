use decibel_net_core::{dbnet_origin, http as nethttp, parse_dbnet, ws as netws, OriginDecision};
use decibel_vault_core::{KeyStore, Vault, VaultError};
use std::collections::HashMap;
use std::sync::Mutex;
use tauri::{Emitter, Manager};

mod ytrelay;
mod adminwin;
mod slot;
mod hang;
mod notify;
mod rpc;
mod screen;
mod tray;
mod overlay;
mod voice;


/// The vault key lives in the OS keychain (Secret Service, Windows Credential Manager, macOS Keychain).
struct OsKeys;

impl KeyStore for OsKeys {
    fn get(&self) -> Result<Option<Vec<u8>>, VaultError> {
        let e = keyring::Entry::new("decibel", "vault-key").map_err(|e| VaultError::Keychain(e.to_string()))?;
        match e.get_secret() {
            Ok(s) => Ok(Some(s)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(err) => Err(VaultError::Keychain(err.to_string())),
        }
    }
    fn set(&self, key: &[u8]) -> Result<(), VaultError> {
        let e = keyring::Entry::new("decibel", "vault-key").map_err(|e| VaultError::Keychain(e.to_string()))?;
        e.set_secret(key).map_err(|e| VaultError::Keychain(e.to_string()))
    }
}

fn vault(app: &tauri::AppHandle) -> Result<Vault<OsKeys>, String> {
    let dir = app.path().app_data_dir().map_err(|e| e.to_string())?;
    Ok(Vault { path: dir.join("vault.bin"), keys: OsKeys })
}

#[tauri::command]
fn vault_load(app: tauri::AppHandle) -> Result<Option<Vec<u8>>, String> {
    vault(&app)?.load().map_err(|e| e.to_string())
}

#[tauri::command]
fn vault_save(app: tauri::AppHandle, bytes: Vec<u8>) -> Result<(), String> {
    vault(&app)?.save(&bytes).map_err(|e| e.to_string())
}

// ---- Server connections through Rust (fingerprint-pinned TLS, see desktop/net-core) ----

/// Open sockets by the id the webview chose (it listens on `net-ws:<id>` before calling open).
#[derive(Default)]
struct Sockets {
    open: Mutex<HashMap<u64, netws::WsHandle>>,
}

#[derive(Clone, serde::Serialize)]
struct WsPayload {
    kind: &'static str,
    #[serde(skip_serializing_if = "Option::is_none")]
    data: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    code: Option<u16>,
    #[serde(skip_serializing_if = "Option::is_none")]
    reason: Option<String>,
}

#[tauri::command]
async fn net_ws_open(app: tauri::AppHandle, socks: tauri::State<'_, Sockets>, id: u64, url: String, fp: String) -> Result<(), String> {
    if !url.starts_with("wss://") {
        return Err("only wss:// is allowed".into());
    }
    if socks.open.lock().unwrap().contains_key(&id) {
        return Err("socket id in use".into());
    }
    let ev = format!("net-ws:{id}");
    let app2 = app.clone();
    let h = netws::open(url, fp, move |e| {
        let p = match e {
            netws::WsEvent::Open => WsPayload { kind: "open", data: None, code: None, reason: None },
            netws::WsEvent::Message(t) => WsPayload { kind: "message", data: Some(t), code: None, reason: None },
            netws::WsEvent::FpMismatch(seen) => {
                if let Some(s) = app2.try_state::<Sockets>() {
                    s.open.lock().unwrap().remove(&id);
                }
                WsPayload { kind: "fp_mismatch", data: None, code: None, reason: Some(seen) }
            }
            netws::WsEvent::Close { code, reason } => {
                if let Some(s) = app2.try_state::<Sockets>() {
                    s.open.lock().unwrap().remove(&id);
                }
                WsPayload { kind: "close", data: None, code: Some(code), reason: Some(reason) }
            }
        };
        let _ = app2.emit(&ev, p);
    });
    socks.open.lock().unwrap().insert(id, h);
    Ok(())
}

#[tauri::command]
fn net_ws_send(socks: tauri::State<'_, Sockets>, id: u64, text: String) {
    if let Some(h) = socks.open.lock().unwrap().get(&id) {
        h.send(text);
    }
}

#[tauri::command]
fn net_ws_close(socks: tauri::State<'_, Sockets>, id: u64, code: u16) {
    if let Some(h) = socks.open.lock().unwrap().remove(&id) {
        h.close(code);
    }
}

/// CORS for the app's own origin only (see net-core `dbnet_origin`).
/// Opens a link from chat in the system browser (never inside the app's window). Web and mail only.
#[tauri::command]
fn open_external(url: String) -> Result<(), String> {
    let lower = url.to_ascii_lowercase();
    if !(lower.starts_with("https://") || lower.starts_with("http://") || lower.starts_with("mailto:")) {
        return Err("only web and mail links".into());
    }
    open::that_detached(&url).map_err(|e| e.to_string())
}

// ---- Updates (tauri-plugin-updater; signed artifacts from the public releases repo) ----

#[derive(serde::Serialize)]
struct UpdateInfo {
    version: String,
    current: String,
    notes: Option<String>,
    /// false for installs that can't replace themselves (Linux .deb): show a download link instead.
    can_install: bool,
    releases_page: String,
}

fn can_self_update() -> bool {
    !cfg!(target_os = "linux") || std::env::var_os("APPIMAGE").is_some()
}

#[tauri::command]
async fn update_check(app: tauri::AppHandle) -> Result<Option<UpdateInfo>, String> {
    use tauri_plugin_updater::UpdaterExt;
    let u = app.updater().map_err(|e| e.to_string())?.check().await.map_err(|e| e.to_string())?;
    Ok(u.map(|u| UpdateInfo {
        version: u.version.clone(),
        current: u.current_version.clone(),
        notes: u.body.clone(),
        can_install: can_self_update(),
        releases_page: option_env!("DECIBEL_RELEASES_PAGE").unwrap_or("").to_string(),
    }))
}

/// Downloads, checks the signature, installs and restarts. Only after the user clicked "Restart now".
#[tauri::command]
async fn update_install(app: tauri::AppHandle) -> Result<(), String> {
    use tauri_plugin_updater::UpdaterExt;
    if !can_self_update() {
        return Err("this install can't update itself".into());
    }
    let Some(u) = app.updater().map_err(|e| e.to_string())?.check().await.map_err(|e| e.to_string())? else {
        return Err("no update available".into());
    };
    u.download_and_install(|_, _| {}, || {}).await.map_err(|e| e.to_string())?;
    app.restart();
}

fn cors(b: tauri::http::response::Builder, origin: &Option<String>) -> tauri::http::response::Builder {
    match origin {
        Some(o) => b
            .header("Access-Control-Allow-Origin", o.as_str())
            .header("Vary", "Origin")
            .header("Access-Control-Allow-Headers", "Authorization, Content-Type")
            .header("Access-Control-Allow-Methods", "GET, POST, OPTIONS"),
        None => b,
    }
}

/// Whether a dbnet URL points at an app's static file (`/apps/<id>/...`).
fn app_file(uri: &str) -> bool {
    parse_dbnet(uri).map(|(_, _, path)| path.starts_with("/apps/") && !path.contains("..")).unwrap_or(false)
}

/// `dbnet://localhost/<host:port>/<fp>/<path>`: HTTP to a server for the webview (images, label, uploads).
async fn dbnet(req: tauri::http::Request<Vec<u8>>) -> tauri::http::Response<Vec<u8>> {
    let raw_origin = req.headers().get("origin").and_then(|v| v.to_str().ok()).map(|s| s.to_string());
    let origin = match dbnet_origin(raw_origin.as_deref()) {
        OriginDecision::Allow(o) => o,
        // App channels run in a sealed frame (opaque origin: "null"): it may fetch its own static files
        // under /apps/ (GET only, never readable cross-site: no CORS headers), and nothing else.
        OriginDecision::Deny if raw_origin.as_deref() == Some("null") && req.method() == tauri::http::Method::GET && app_file(&req.uri().to_string()) => None,
        OriginDecision::Deny => return tauri::http::Response::builder().status(403).body(b"not allowed".to_vec()).unwrap(),
    };
    if req.method() == tauri::http::Method::OPTIONS {
        return cors(tauri::http::Response::builder().status(204), &origin).body(Vec::new()).unwrap();
    }
    let Some((hp, fp, path)) = parse_dbnet(&req.uri().to_string()) else {
        return cors(tauri::http::Response::builder().status(400), &origin).body(b"bad dbnet url".to_vec()).unwrap();
    };
    let headers = req
        .headers()
        .iter()
        // range: video/audio players ask for parts of a file (seeking).
        .filter(|(k, _)| matches!(k.as_str(), "authorization" | "content-type" | "range"))
        .filter_map(|(k, v)| Some((k.to_string(), v.to_str().ok()?.to_string())))
        .collect();
    let method = req.method().as_str().to_string();
    match nethttp::request(&method, &hp, &fp, &path, headers, req.into_body()).await {
        Ok(r) => {
            let mut b = cors(tauri::http::Response::builder().status(r.status), &origin);
            for (k, v) in r.headers.iter().filter(|(k, _)| matches!(k.as_str(), "content-type" | "content-disposition" | "cache-control" | "content-range" | "accept-ranges" | "content-security-policy" | "x-content-type-options")) {
                b = b.header(k, v);
            }
            // Our own rules on top of the server's (every CSP header applies), so a host can't loosen them.
            if let Some(csp) = enforced_csp(&path) {
                b = b.header("content-security-policy", csp).header("x-content-type-options", "nosniff");
            }
            b.body(r.body).unwrap()
        }
        Err(nethttp::HttpError::FpMismatch(seen)) => cors(tauri::http::Response::builder().status(502), &origin).body(format!("fp_mismatch:{seen}").into_bytes()).unwrap(),
        Err(nethttp::HttpError::Other(e)) => cors(tauri::http::Response::builder().status(502), &origin).body(e.into_bytes()).unwrap(),
    }
}

/// App channel pages: sealed, no network beyond their own files (the same rules an honest server sends).
const APP_CSP: &str = "sandbox allow-scripts allow-forms; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; media-src 'self'; connect-src 'none'; form-action 'none'; base-uri 'none'";

/// The policy the app adds itself for a server path: app pages get APP_CSP, uploaded files are
/// never documents that can run anything.
fn enforced_csp(path: &str) -> Option<&'static str> {
    if path.starts_with("/apps/") {
        Some(APP_CSP)
    } else if path.starts_with("/f/") {
        Some("sandbox; default-src 'none'")
    } else {
        None
    }
}

/// Save a server file into the Downloads folder (webviews can't download from dbnet://; it crashed).
/// Returns the saved path.
#[tauri::command]
async fn net_download(app: tauri::AppHandle, host_port: String, fp: String, hash: String, name: String) -> Result<String, String> {
    if hash.len() != 64 || !hash.bytes().all(|b| b.is_ascii_hexdigit()) {
        return Err("bad file id".into());
    }
    let r = nethttp::request("GET", &host_port, &fp, &format!("/f/{hash}"), Vec::new(), Vec::new())
        .await
        .map_err(|e| match e {
            nethttp::HttpError::FpMismatch(seen) => format!("fp_mismatch:{seen}"),
            nethttp::HttpError::Other(e) => e,
        })?;
    if r.status != 200 {
        return Err(format!("the server answered {}", r.status));
    }
    let dir = app.path().download_dir().map_err(|e| e.to_string())?;
    let path = unique_path(&dir, &safe_file_name(&name));
    std::fs::write(&path, &r.body).map_err(|e| e.to_string())?;
    mark_from_internet(&path);
    Ok(path.to_string_lossy().into_owned())
}

/// The headers sent on to the server, taken from our own x-db-* headers only.
fn forward_headers(auth: Option<String>, content_type: Option<String>) -> Vec<(String, String)> {
    let mut h = Vec::new();
    if let Some(a) = auth {
        h.push(("authorization".to_string(), a));
    }
    if let Some(c) = content_type {
        h.push(("content-type".to_string(), c));
    }
    h
}

/// Save bytes the app already has (decrypted DM attachments) into Downloads. Raw IPC body; the file
/// name comes URI-encoded in the x-db-name header. Returns the saved path.
#[tauri::command]
fn save_bytes(app: tauri::AppHandle, request: tauri::ipc::Request<'_>) -> Result<String, String> {
    let name = request
        .headers()
        .get("x-db-name")
        .and_then(|v| v.to_str().ok())
        .map(|s| urlencoding_decode(s))
        .unwrap_or_else(|| "download".into());
    let tauri::ipc::InvokeBody::Raw(bytes) = request.body() else {
        return Err("expected a raw body".into());
    };
    let dir = app.path().download_dir().map_err(|e| e.to_string())?;
    let path = unique_path(&dir, &safe_file_name(&name));
    std::fs::write(&path, bytes).map_err(|e| e.to_string())?;
    mark_from_internet(&path);
    Ok(path.to_string_lossy().into_owned())
}

/// Minimal percent-decoding (encodeURIComponent output); invalid sequences stay as they are.
fn urlencoding_decode(s: &str) -> String {
    let b = s.as_bytes();
    let mut out = Vec::with_capacity(b.len());
    let mut i = 0;
    while i < b.len() {
        if b[i] == b'%' && i + 2 < b.len() {
            if let Ok(v) = u8::from_str_radix(&s[i + 1..i + 3], 16) {
                out.push(v);
                i += 3;
                continue;
            }
        }
        out.push(b[i]);
        i += 1;
    }
    String::from_utf8_lossy(&out).into_owned()
}

/// A plain file name: no folders, no characters Windows rejects, at most 120 chars.
/// Windows: tag a saved file as downloaded from the internet ("Mark of the Web"), like browsers do,
/// so SmartScreen and Office's Protected View check it when it is opened. Best effort.
fn mark_from_internet(path: &std::path::Path) {
    #[cfg(windows)]
    {
        let mut ads = path.as_os_str().to_owned();
        ads.push(":Zone.Identifier");
        let _ = std::fs::write(std::path::PathBuf::from(ads), "[ZoneTransfer]\r\nZoneId=3\r\n");
    }
    #[cfg(not(windows))]
    let _ = path;
}

/// Right-to-left overrides and other bidi controls can make 'gpj.exe' look like 'exe.jpg'.
fn is_bidi_control(c: char) -> bool {
    matches!(c, '\u{200e}' | '\u{200f}' | '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}')
}

fn safe_file_name(name: &str) -> String {
    let base = name.rsplit(['/', '\\']).next().unwrap_or("");
    let clean: String = base.chars().filter(|c| !is_bidi_control(*c)).map(|c| if c.is_control() || "<>:\"|?*".contains(c) { '_' } else { c }).take(120).collect();
    let clean = clean.trim().trim_matches('.').to_string();
    if clean.is_empty() { "download".into() } else { clean }
}

fn unique_path(dir: &std::path::Path, name: &str) -> std::path::PathBuf {
    let p = dir.join(name);
    if !p.exists() {
        return p;
    }
    let (stem, ext) = match name.rfind('.') {
        Some(i) if i > 0 => (&name[..i], &name[i..]),
        _ => (name, ""),
    };
    (1..1000).map(|i| dir.join(format!("{stem} ({i}){ext}"))).find(|p| !p.exists()).unwrap_or(p)
}

/// Uploads (POST with a file) go through here with the bytes as the raw IPC body: webviews drop
/// file bodies sent to the dbnet:// scheme (avatars arrived as 0-byte files). Headers carry the target:
/// x-db-host, x-db-fp, x-db-path (must start with /api/), and optional x-db-auth / x-db-ct.
/// (Not Authorization / Content-Type: Tauri's IPC overwrites Content-Type with application/octet-stream,
/// which lost the multipart boundary: "multipart field 'file' required".)
#[tauri::command]
async fn net_http(request: tauri::ipc::Request<'_>) -> Result<tauri::ipc::Response, String> {
    let h = request.headers();
    let get = |k: &str| h.get(k).and_then(|v| v.to_str().ok()).map(|s| s.to_string());
    let (Some(hp), Some(fp), Some(path)) = (get("x-db-host"), get("x-db-fp"), get("x-db-path")) else {
        return Err("missing x-db-host / x-db-fp / x-db-path".into());
    };
    if !path.starts_with("/api/") {
        return Err("only /api/ paths".into());
    }
    let headers = forward_headers(get("x-db-auth"), get("x-db-ct"));
    let body = match request.body() {
        tauri::ipc::InvokeBody::Raw(b) => b.clone(),
        _ => return Err("expected a raw body".into()),
    };
    match nethttp::request("POST", &hp, &fp, &path, headers, body).await {
        Ok(r) => {
            let mut out = Vec::with_capacity(r.body.len() + 4);
            out.extend_from_slice(&r.status.to_be_bytes()); // 2 bytes status, then the body
            out.extend_from_slice(&r.body);
            Ok(tauri::ipc::Response::new(out))
        }
        Err(nethttp::HttpError::FpMismatch(seen)) => Err(format!("fp_mismatch:{seen}")),
        Err(nethttp::HttpError::Other(e)) => Err(e),
    }
}

/// decibel:// links the app was started with (clicking an invite while the app is closed). The
/// webview takes them once it is ready to handle them.
#[derive(Default)]
struct StartupInvites(Mutex<Vec<String>>);

#[tauri::command]
fn startup_invites(s: tauri::State<'_, StartupInvites>) -> Vec<String> {
    std::mem::take(&mut *s.0.lock().unwrap())
}

fn forward_invites(app: &tauri::AppHandle, args: impl IntoIterator<Item = String>) {
    for a in args {
        if a.starts_with("decibel://") {
            let _ = app.emit("decibel-invite", a);
        }
    }
    tray::show_main(app);
}

/// Argument the OS autostart entry passes, so we know to start in the tray.
const AUTOSTART_ARG: &str = "--autostart";

fn started_hidden(mut args: impl Iterator<Item = String>) -> bool { args.any(|a| a == AUTOSTART_ARG) }

/// Whether registering for notifications worked at start (shown in Settings > Notifications).
struct NotifyStatus(Option<String>);

#[tauri::command]
fn notify_status(st: tauri::State<NotifyStatus>) -> Option<String> {
    st.0.clone()
}

/// App icon variant (Settings > Appearance, Max's picks C1-C4): the window/taskbar icon. The tray keeps
/// its status icons. Unknown names fall back to the normal icon.
#[tauri::command]
async fn app_set_icon(app: tauri::AppHandle, variant: String) -> Result<(), String> {
    let bytes: &[u8] = match variant.as_str() {
        "coral" => include_bytes!("../icons/variants/coral.png"),
        "dawn" => include_bytes!("../icons/variants/dawn.png"),
        "mono" => include_bytes!("../icons/variants/mono.png"),
        _ => include_bytes!("../icons/variants/dusk.png"),
    };
    let img = tauri::image::Image::from_bytes(bytes).map_err(|e| e.to_string())?;
    if let Some(w) = app.get_webview_window("main") {
        w.set_icon(img).map_err(|e| e.to_string())?;
    }
    Ok(())
}

/// Where the hang watchdog writes (Settings > About), if it wrote anything.
#[tauri::command]
fn hang_log_path(app: tauri::AppHandle) -> Option<String> {
    hang::log_path(&app).filter(|p| p.exists()).map(|p| p.display().to_string())
}

/// GET a public document (community directory lists) for the webview, whose content policy only lets it
/// reach Decibel servers. https only, 2 MB at most; the answer is 2 bytes status + body.
#[tauri::command]
async fn public_get(url: String) -> Result<tauri::ipc::Response, String> {
    let (status, body) = nethttp::public_get(&url, 2 << 20).await?;
    let mut out = Vec::with_capacity(body.len() + 2);
    out.extend_from_slice(&status.to_be_bytes());
    out.extend_from_slice(&body);
    Ok(tauri::ipc::Response::new(out))
}

/// Debug: DECIBEL_SELFTEST=1 makes the client run lib/desktop/selftest.ts and report here.
#[tauri::command]
fn selftest_enabled() -> bool {
    std::env::var("DECIBEL_SELFTEST").is_ok_and(|v| v == "1")
}

/// Debug: DECIBEL_SELFTEST_ADMIN="<host:port> <fp> <fragment>" makes the self-test open that server's
/// admin window (adminwin.rs) and check its sign-in went through (tools/e2e/desktop-admin.sh).
#[tauri::command]
fn selftest_admin() -> Option<Vec<String>> {
    if !selftest_enabled() {
        return None;
    }
    let v: Vec<String> = std::env::var("DECIBEL_SELFTEST_ADMIN").ok()?.split_whitespace().map(|s| s.to_string()).collect();
    (v.len() == 3).then_some(v)
}

/// Prints the self-test's JSON line and quits (only while DECIBEL_SELFTEST=1).
#[tauri::command]
fn selftest_report(app: tauri::AppHandle, report: String) {
    if selftest_enabled() {
        println!("SELFTEST {report}");
        app.exit(0);
    }
}

pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, argv, _cwd| forward_invites(app, argv)))
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(tauri_plugin_process::init())
        .plugin(tauri_plugin_global_shortcut::Builder::new().build())
        .plugin(tauri_plugin_notification::init())
        // "Start with the computer" (Settings > Desktop app). Started that way, the app waits in the tray.
        .plugin(tauri_plugin_autostart::init(tauri_plugin_autostart::MacosLauncher::LaunchAgent, Some(vec![AUTOSTART_ARG])))
        .manage(voice::Voice::default())
        .manage(tray::Tray::default())
        .manage(Sockets::default())
        .manage(rpc::Rpc::default())
        .manage(rpc::DiscordPresence::default())
        .manage(screen::Screen::default())
        .manage(screen::Share::default())
        .manage(StartupInvites(Mutex::new(std::env::args().filter(|a| a.starts_with("decibel://")).collect())))
        .register_asynchronous_uri_scheme_protocol("dbnet", |_ctx, req, responder| {
            tauri::async_runtime::spawn(async move { responder.respond(dbnet(req).await) });
        })
        .manage(adminwin::AdminWindows::default())
        .register_asynchronous_uri_scheme_protocol("dbadmin", |ctx, req, responder| {
            let (app, label) = (ctx.app_handle().clone(), ctx.webview_label().to_string());
            tauri::async_runtime::spawn(async move { responder.respond(adminwin::handle(app, label, req).await) });
        })
        .invoke_handler({ let h: Box<dyn Fn(tauri::ipc::Invoke) -> bool + Send + Sync> = Box::new(tauri::generate_handler![vault_load, vault_save, net_http, net_download, save_bytes, net_ws_open, net_ws_send, net_ws_close, startup_invites, open_external, update_check, update_install,
            voice::voice_open, voice::voice_answer, voice::voice_set_transmit, voice::voice_set_gate, voice::voice_set_deafened, voice::voice_set_volume, voice::voice_clip_keep, voice::voice_clip_allow, voice::voice_clip_save,
            voice::voice_update, voice::voice_stats, voice::voice_close, voice::voice_devices, voice::voice_mic_test,
            voice::voice_session_type, voice::voice_ptt_set, notify::notify, notify_status, ytrelay::yt_relay,
            tray::tray_set_state, tray::tray_set_badge, overlay::overlay_show, overlay::overlay_hide, overlay::overlay_update, tray::tray_set_close_to_tray, tray::app_quit, tray::app_exit_now, rpc::rpc_start, rpc::rpc_stop, rpc::discord_presence,
            screen::screen_watch_answer, screen::screen_watch_close, screen::screen_view, screen::screen_resize, screen::screen_unview, screen::screen_ack, screen::screen_watch_stats,
            screen::share_sources, screen::share_audio_apps, screen::share_start, screen::share_stop, screen::share_stats, screen::share_preview, screen::share_preview_ack, screen::share_unpreview, hang_log_path, app_set_icon, selftest_enabled, selftest_report, public_get, adminwin::open_admin_window, adminwin::admin_window_log, adminwin::admin_window_probe, selftest_admin]);
            move |inv: tauri::ipc::Invoke| {
                // A server's admin panel (adminwin.rs) runs the server's code: none of the app's commands for it.
                if adminwin::is_admin_label(inv.message.webview().label()) { inv.resolver.reject("not allowed in the admin window"); return true }
                hang::record(inv.message.command()); h(inv)
            } })
        .setup(|app| {
            hang::start(app.handle().clone());
            let reg = notify::register(app.handle());
            app.manage(NotifyStatus(reg.err()));
            #[cfg(any(windows, target_os = "linux"))]
            {
                use tauri_plugin_deep_link::DeepLinkExt;
                let _ = app.deep_link().register_all();
            }
            use tauri_plugin_deep_link::DeepLinkExt;
            let handle = app.handle().clone();
            app.deep_link().on_open_url(move |e| forward_invites(&handle, e.urls().into_iter().map(|u| u.to_string())));
            let tray_ok = match tray::setup(app.handle()) {
                Ok(()) => true,
                Err(e) => {
                    eprintln!("tray: {e}"); // no tray on this desktop: closing then quits
                    app.state::<tray::Tray>().close_to_tray.store(false, std::sync::atomic::Ordering::Relaxed);
                    false
                }
            };
            // Started with the computer: stay in the tray (only if there is one to get back from).
            if tray_ok && started_hidden(std::env::args()) {
                if let Some(w) = app.get_webview_window("main") { let _ = w.hide(); }
            }
            Ok(())
        })
        .on_window_event(|w, ev| {
            if let tauri::WindowEvent::CloseRequested { api, .. } = ev {
                if w.app_handle().state::<tray::Tray>().close_to_tray.load(std::sync::atomic::Ordering::Relaxed) {
                    api.prevent_close();
                    let _ = w.hide();
                }
            }
        })
        .run(tauri::generate_context!())
        .expect("error while running Decibel");
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn forwards_only_our_headers() {
        let h = forward_headers(Some("Bearer x".into()), Some("multipart/form-data; boundary=abc".into()));
        assert_eq!(h, vec![("authorization".into(), "Bearer x".into()), ("content-type".into(), "multipart/form-data; boundary=abc".into())]);
        assert!(forward_headers(None, None).is_empty());
    }

    #[test]
    fn autostart_starts_hidden() {
        assert!(started_hidden(["decibel".to_string(), "--autostart".to_string()].into_iter()));
        assert!(!started_hidden(["decibel".to_string(), "decibel://join".to_string()].into_iter()));
    }

    #[test]
    fn percent_decoding() {
        assert_eq!(urlencoding_decode("caf%C3%A9%20pic.png"), "café pic.png");
        assert_eq!(urlencoding_decode("100%"), "100%");
        assert_eq!(urlencoding_decode("a%zzb"), "a%zzb");
        assert_eq!(urlencoding_decode("%2"), "%2");
    }

    #[test]
    fn app_pages_get_our_policy() {
        assert!(enforced_csp("/apps/watch/").unwrap().contains("connect-src 'none'"));
        assert!(enforced_csp("/apps/watch/app.js").unwrap().starts_with("sandbox allow-scripts"));
        assert_eq!(enforced_csp("/f/abc?still=1"), Some("sandbox; default-src 'none'"));
        assert_eq!(enforced_csp("/api/upload"), None);
    }

    #[test]
    fn file_names_are_plain() {
        assert_eq!(safe_file_name("../../etc/passwd"), "passwd");
        assert_eq!(safe_file_name("C:\\x\\a<b>.gif"), "a_b_.gif");
        assert_eq!(safe_file_name(".."), "download");
        assert_eq!(safe_file_name(""), "download");
        assert_eq!(safe_file_name("holiday\u{202e}gpj.exe"), "holidaygpj.exe");
    }

    #[test]
    fn unique_paths_count_up() {
        let d = std::env::temp_dir().join(format!("dbtest-{}", std::process::id()));
        std::fs::create_dir_all(&d).unwrap();
        std::fs::write(d.join("a.gif"), b"x").unwrap();
        assert_eq!(unique_path(&d, "a.gif"), d.join("a (1).gif"));
        assert_eq!(unique_path(&d, "b.gif"), d.join("b.gif"));
        std::fs::remove_dir_all(&d).unwrap();
    }
}
