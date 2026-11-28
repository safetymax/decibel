//! Game activity: a Discord-compatible local Rich Presence server (desktop/rpc-core), started only
//! while the user shares their activity (otherwise it could take Discord's socket). Updates go to
//! the webview as "rpc-activity"; the webview decides what to share and with whom.
use decibel_rpc_core::{listen, Listening};
use std::sync::Mutex;
use tauri::{AppHandle, Emitter, State};

#[derive(Default)]
pub struct Rpc(Mutex<Option<Listening>>);

#[tauri::command]
pub async fn rpc_start(app: AppHandle, rpc: State<'_, Rpc>) -> Result<String, String> {
    if let Some(l) = rpc.0.lock().unwrap().as_ref() {
        return Ok(l.name.clone());
    }
    let (tx, mut rx) = tokio::sync::mpsc::unbounded_channel();
    #[cfg(unix)]
    let l = listen(decibel_rpc_core::socket_dir(), tx).await.map_err(|e| e.to_string())?;
    #[cfg(windows)]
    let l = listen(tx).await.map_err(|e| e.to_string())?;
    let name = l.name.clone();
    *rpc.0.lock().unwrap() = Some(l);
    tauri::async_runtime::spawn(async move {
        while let Some(u) = rx.recv().await {
            let _ = app.emit("rpc-activity", serde_json::json!({ "conn": u.conn, "client_id": u.client_id, "name": u.name, "activity": u.activity }));
        }
    });
    Ok(name)
}

#[tauri::command]
pub fn rpc_stop(rpc: State<'_, Rpc>) {
    rpc.0.lock().unwrap().take();
}

// ---- Show Decibel in the Discord app (opt-in; Settings > Game activity) ----
use decibel_rpc_core::presence::Presence;

#[derive(Default)]
pub struct DiscordPresence(tokio::sync::Mutex<Option<Presence>>);

/// Set (or clear with null) Decibel's activity in the local Discord app. Errors when Discord isn't
/// running; the app tries again later.
#[tauri::command]
pub async fn discord_presence(st: State<'_, DiscordPresence>, client_id: String, activity: Option<serde_json::Value>) -> Result<(), String> {
    let mut g = st.0.lock().await;
    for attempt in 0..2 {
        if g.is_none() {
            if activity.is_none() {
                return Ok(()); // nothing to clear
            }
            #[cfg(unix)]
            let p = Presence::connect(&client_id, &[decibel_rpc_core::socket_dir()]).await;
            #[cfg(windows)]
            let p = Presence::connect(&client_id).await;
            *g = Some(p.map_err(|e| e.to_string())?);
        }
        match g.as_mut().unwrap().set(activity.clone()).await {
            Ok(()) => return Ok(()),
            Err(e) => {
                *g = None; // Discord restarted or went away: reconnect once
                if attempt == 1 {
                    return Err(e.to_string());
                }
            }
        }
    }
    Ok(())
}
