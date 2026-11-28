//! A Discord-compatible local RPC server (Rich Presence only). Games that support Discord Rich
//! Presence connect to `discord-ipc-N` and send SET_ACTIVITY; we turn that into [`Update`]s. Nothing
//! is sent anywhere from here: the app decides (opt-in) whether to share it with servers.
//!
//! Wire format: `op: u32 LE | len: u32 LE | JSON`. Ops: 0 HANDSHAKE, 1 FRAME, 2 CLOSE, 3 PING, 4 PONG.
use serde_json::{json, Value};
use std::sync::atomic::{AtomicU64, Ordering};
use tokio::io::{AsyncRead, AsyncReadExt, AsyncWrite, AsyncWriteExt};
use tokio::sync::mpsc;

pub mod presence;

pub const MAX_FRAME: usize = 64 * 1024;

/// What a game said. `activity: None` = it cleared its activity or disconnected.
#[derive(Debug, Clone, PartialEq)]
pub struct Update {
    /// Connection id (several games at once).
    pub conn: u64,
    pub client_id: String,
    pub pid: Option<u32>,
    /// Name to show: the activity's own name, else the game's process name, else "a game".
    pub name: String,
    pub activity: Option<Value>,
}

static NEXT: AtomicU64 = AtomicU64::new(1);

pub async fn read_frame<R: AsyncRead + Unpin>(r: &mut R) -> std::io::Result<(u32, Value)> {
    let mut h = [0u8; 8];
    r.read_exact(&mut h).await?;
    let op = u32::from_le_bytes(h[0..4].try_into().unwrap());
    let len = u32::from_le_bytes(h[4..8].try_into().unwrap()) as usize;
    if len > MAX_FRAME {
        return Err(std::io::Error::new(std::io::ErrorKind::InvalidData, "frame too large"));
    }
    let mut b = vec![0u8; len];
    r.read_exact(&mut b).await?;
    let v = if b.is_empty() { Value::Null } else { serde_json::from_slice(&b).map_err(|e| std::io::Error::new(std::io::ErrorKind::InvalidData, e))? };
    Ok((op, v))
}

pub async fn write_frame<W: AsyncWrite + Unpin>(w: &mut W, op: u32, v: &Value) -> std::io::Result<()> {
    let b = serde_json::to_vec(v).unwrap_or_default();
    let mut out = Vec::with_capacity(8 + b.len());
    out.extend_from_slice(&op.to_le_bytes());
    out.extend_from_slice(&(b.len() as u32).to_le_bytes());
    out.extend_from_slice(&b);
    w.write_all(&out).await?;
    w.flush().await
}

fn ready() -> Value {
    json!({ "cmd": "DISPATCH", "evt": "READY", "nonce": null, "data": {
        "v": 1,
        "config": { "cdn_host": "cdn.discordapp.com", "api_endpoint": "//discord.com/api", "environment": "production" },
        "user": { "id": "0", "username": "decibel", "discriminator": "0", "global_name": "Decibel", "avatar": null, "bot": false, "flags": 0, "premium_type": 0 }
    }})
}

/// "valheim.x86_64" -> "Valheim", "Minecraft-Launcher.exe" -> "Minecraft Launcher".
pub fn pretty_process_name(exe: &str) -> String {
    let base = exe.rsplit(['/', '\\']).next().unwrap_or(exe);
    let base = base.split('.').next().unwrap_or(base);
    let words: Vec<String> = base
        .split(['-', '_', ' '])
        .filter(|w| !w.is_empty())
        .map(|w| {
            let mut c = w.chars();
            match c.next() {
                Some(f) => f.to_uppercase().collect::<String>() + c.as_str(),
                None => String::new(),
            }
        })
        .collect();
    words.join(" ")
}

/// The executable name of a process (best effort).
pub fn process_name(pid: u32) -> Option<String> {
    #[cfg(target_os = "linux")]
    {
        let exe = std::fs::read_link(format!("/proc/{pid}/exe")).ok().map(|p| p.to_string_lossy().into_owned());
        return exe.or_else(|| std::fs::read_to_string(format!("/proc/{pid}/comm")).ok().map(|s| s.trim().to_string())).filter(|s| !s.is_empty());
    }
    #[cfg(windows)]
    {
        use windows_sys::Win32::Foundation::CloseHandle;
        use windows_sys::Win32::System::Threading::{OpenProcess, QueryFullProcessImageNameW, PROCESS_QUERY_LIMITED_INFORMATION};
        unsafe {
            let h = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, 0, pid);
            if h.is_null() {
                return None;
            }
            let mut buf = [0u16; 1024];
            let mut len = buf.len() as u32;
            let ok = QueryFullProcessImageNameW(h, 0, buf.as_mut_ptr(), &mut len);
            CloseHandle(h);
            if ok == 0 {
                return None;
            }
            return Some(String::from_utf16_lossy(&buf[..len as usize]));
        }
    }
    #[allow(unreachable_code)]
    {
        let _ = pid;
        None
    }
}

/// Serve one connection until it closes. Updates go to `tx`; a disconnect sends a clearing update.
pub async fn serve<S: AsyncRead + AsyncWrite + Unpin>(mut s: S, tx: mpsc::UnboundedSender<Update>) {
    let conn = NEXT.fetch_add(1, Ordering::Relaxed);
    let mut client_id = String::new();
    let mut last_pid = None;
    let mut had = false;
    loop {
        let Ok((op, v)) = read_frame(&mut s).await else { break };
        match op {
            0 => {
                client_id = v.get("client_id").and_then(|c| c.as_str()).unwrap_or_default().chars().take(32).collect();
                if write_frame(&mut s, 1, &ready()).await.is_err() {
                    break;
                }
            }
            1 => {
                let cmd = v.get("cmd").and_then(|c| c.as_str()).unwrap_or_default().to_string();
                let nonce = v.get("nonce").cloned().unwrap_or(Value::Null);
                let mut data = Value::Null;
                if cmd == "SET_ACTIVITY" {
                    let args = v.get("args").cloned().unwrap_or(Value::Null);
                    let pid = args.get("pid").and_then(|p| p.as_u64()).map(|p| p as u32);
                    last_pid = pid.or(last_pid);
                    let activity = args.get("activity").cloned().filter(|a| a.is_object());
                    let name = activity
                        .as_ref()
                        .and_then(|a| a.get("name").and_then(|n| n.as_str()).map(|s| s.to_string()))
                        .filter(|s| !s.trim().is_empty())
                        .or_else(|| last_pid.and_then(process_name).map(|p| pretty_process_name(&p)))
                        .filter(|s| !s.is_empty())
                        .unwrap_or_else(|| "a game".into());
                    had = activity.is_some();
                    data = activity.clone().unwrap_or(Value::Null);
                    let _ = tx.send(Update { conn, client_id: client_id.clone(), pid: last_pid, name, activity });
                }
                let reply = json!({ "cmd": cmd, "data": data, "evt": null, "nonce": nonce });
                if write_frame(&mut s, 1, &reply).await.is_err() {
                    break;
                }
            }
            3 => {
                if write_frame(&mut s, 4, &v).await.is_err() {
                    break;
                }
            }
            _ => break, // 2 = CLOSE, anything else: hang up
        }
    }
    if had {
        let _ = tx.send(Update { conn, client_id, pid: last_pid, name: String::new(), activity: None });
    }
}

/// A running listener; dropping it stops accepting new games (and removes the socket file).
pub struct Listening {
    pub name: String,
    task: tokio::task::JoinHandle<()>,
    path: Option<std::path::PathBuf>,
}

impl Drop for Listening {
    fn drop(&mut self) {
        self.task.abort();
        if let Some(p) = &self.path {
            let _ = std::fs::remove_file(p);
        }
    }
}

/// Where the sockets live on Linux/macOS (Discord's order).
#[cfg(unix)]
pub fn socket_dir() -> std::path::PathBuf {
    for k in ["XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"] {
        if let Ok(v) = std::env::var(k) {
            if !v.is_empty() {
                return v.into();
            }
        }
    }
    "/tmp".into()
}

/// Start listening on the first free `discord-ipc-N`. Returns the name it took (e.g. "discord-ipc-1":
/// a higher number usually means Discord itself is running and games will report there first).
#[cfg(unix)]
pub async fn listen(dir: std::path::PathBuf, tx: mpsc::UnboundedSender<Update>) -> std::io::Result<Listening> {
    use tokio::net::{UnixListener, UnixStream};
    for n in 0..10 {
        let name = format!("discord-ipc-{n}");
        let path = dir.join(&name);
        if path.exists() {
            if UnixStream::connect(&path).await.is_ok() {
                continue; // somebody (Discord) is listening there
            }
            let _ = std::fs::remove_file(&path); // stale socket file
        }
        let Ok(l) = UnixListener::bind(&path) else { continue };
        let task = tokio::spawn(async move {
            while let Ok((s, _)) = l.accept().await {
                tokio::spawn(serve(s, tx.clone()));
            }
        });
        return Ok(Listening { name, task, path: Some(path) });
    }
    Err(std::io::Error::new(std::io::ErrorKind::AddrInUse, "all discord-ipc sockets are taken"))
}

#[cfg(windows)]
pub async fn listen(tx: mpsc::UnboundedSender<Update>) -> std::io::Result<Listening> {
    use tokio::net::windows::named_pipe::{ClientOptions, ServerOptions};
    for n in 0..10 {
        let name = format!(r"\\.\pipe\discord-ipc-{n}");
        if ClientOptions::new().open(&name).is_ok() {
            continue; // taken (Discord is running)
        }
        let Ok(first) = ServerOptions::new().first_pipe_instance(true).create(&name) else { continue };
        let pipe = name.clone();
        let task = tokio::spawn(async move {
            let mut server = first;
            loop {
                if server.connect().await.is_err() {
                    break;
                }
                let Ok(next) = ServerOptions::new().create(&pipe) else { break };
                let conn = std::mem::replace(&mut server, next);
                tokio::spawn(serve(conn, tx.clone()));
            }
        });
        return Ok(Listening { name: format!("discord-ipc-{n}"), task, path: None });
    }
    Err(std::io::Error::new(std::io::ErrorKind::AddrInUse, "all discord-ipc pipes are taken"))
}
