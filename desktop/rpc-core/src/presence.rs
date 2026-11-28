//! The other direction: show Decibel itself in the Discord app ("Using Decibel", "In voice"). We
//! connect to Discord's local `discord-ipc-N` as a Rich Presence client. Only the local Discord app
//! hears it; nothing is sent anywhere from Decibel. Our own listener (and other Decibel instances)
//! answer READY with user id "0": those are skipped.
use crate::{read_frame, write_frame};
use serde_json::{json, Value};

#[cfg(unix)]
type Stream = tokio::net::UnixStream;
#[cfg(windows)]
type Stream = tokio::net::windows::named_pipe::NamedPipeClient;

pub struct Presence {
    s: Stream,
    nonce: u64,
}

/// Where Discord may listen on Linux/macOS: the runtime dir, plus its snap and flatpak folders.
#[cfg(unix)]
pub fn candidates(dirs: &[std::path::PathBuf]) -> Vec<std::path::PathBuf> {
    let mut out = vec![];
    for d in dirs {
        for sub in ["", "snap.discord", "app/com.discordapp.Discord", "snap.discord-canary", "app/com.discordapp.DiscordCanary"] {
            for n in 0..10 {
                out.push(d.join(sub).join(format!("discord-ipc-{n}")));
            }
        }
    }
    out
}

impl Presence {
    /// Find the Discord app and say hello as `client_id` (a Discord application id).
    #[cfg(unix)]
    pub async fn connect(client_id: &str, dirs: &[std::path::PathBuf]) -> std::io::Result<Self> {
        for p in candidates(dirs) {
            if !p.exists() {
                continue;
            }
            let Ok(s) = Stream::connect(&p).await else { continue };
            if let Ok(me) = Self::hello(s, client_id).await {
                return Ok(me);
            }
        }
        Err(std::io::Error::new(std::io::ErrorKind::NotFound, "Discord isn't running"))
    }

    #[cfg(windows)]
    pub async fn connect(client_id: &str) -> std::io::Result<Self> {
        use tokio::net::windows::named_pipe::ClientOptions;
        for n in 0..10 {
            let Ok(s) = ClientOptions::new().open(format!(r"\\.\pipe\discord-ipc-{n}")) else { continue };
            if let Ok(me) = Self::hello(s, client_id).await {
                return Ok(me);
            }
        }
        Err(std::io::Error::new(std::io::ErrorKind::NotFound, "Discord isn't running"))
    }

    async fn hello(mut s: Stream, client_id: &str) -> std::io::Result<Self> {
        write_frame(&mut s, 0, &json!({ "v": 1, "client_id": client_id })).await?;
        let (op, v) = tokio::time::timeout(std::time::Duration::from_secs(3), read_frame(&mut s))
            .await
            .map_err(|_| std::io::Error::new(std::io::ErrorKind::TimedOut, "no answer"))??;
        if op != 1 || v.get("evt").and_then(|e| e.as_str()) != Some("READY") {
            return Err(std::io::Error::new(std::io::ErrorKind::InvalidData, "not Discord"));
        }
        if v.pointer("/data/user/id").and_then(|i| i.as_str()) == Some("0") {
            return Err(std::io::Error::new(std::io::ErrorKind::InvalidData, "that's Decibel's own listener"));
        }
        Ok(Self { s, nonce: 0 })
    }

    /// Show an activity (Discord's activity object) or clear it (None).
    pub async fn set(&mut self, activity: Option<Value>) -> std::io::Result<()> {
        self.nonce += 1;
        let frame = json!({ "cmd": "SET_ACTIVITY", "args": { "pid": std::process::id(), "activity": activity }, "nonce": self.nonce.to_string() });
        write_frame(&mut self.s, 1, &frame).await?;
        let (_, reply) = tokio::time::timeout(std::time::Duration::from_secs(3), read_frame(&mut self.s))
            .await
            .map_err(|_| std::io::Error::new(std::io::ErrorKind::TimedOut, "no answer"))??;
        if reply.get("evt").and_then(|e| e.as_str()) == Some("ERROR") {
            let msg = reply.pointer("/data/message").and_then(|m| m.as_str()).unwrap_or("Discord refused it");
            return Err(std::io::Error::new(std::io::ErrorKind::Other, msg.to_string()));
        }
        Ok(())
    }
}
