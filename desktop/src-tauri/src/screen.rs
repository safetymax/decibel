//! Screen share viewing commands (voice-core/src/screen.rs does the work).
use std::sync::Arc;

use decibel_voice_core::screen::{ScreenWatch, StreamStats};
use tauri::ipc::{Channel, InvokeResponseBody};
use tauri::{AppHandle, Emitter, Manager, State};

#[derive(Default)]
pub struct Screen(crate::slot::Slot<ScreenWatch>);

fn new_watch(app: &AppHandle) -> ScreenWatch {
    let app2 = app.clone();
    let w = ScreenWatch::new(Arc::new(move |token, on| {
        let _ = app2.emit("screen-stream", serde_json::json!({ "token": token, "on": on }));
    }));
    // A share's sound plays through the voice call's mixer as "share:<token>" (volume via voice_set_volume).
    let app3 = app.clone();
    w.set_on_audio(Arc::new(move |token, data| {
        let Some(e) = app3.state::<crate::voice::Voice>().engine() else { return };
        let key = format!("share:{token}");
        match data {
            Some(d) => e.push_extra(&key, d),
            None => e.remove_extra(&key),
        }
    }));
    w
}

/// The watch connection for `id` (the webview's watch session): kept across renegotiations, a new
/// one when the id changes (a late close for the old id then leaves it alone; see slot.rs).
fn watch(app: &AppHandle, s: &Screen, id: &str) -> ScreenWatch {
    match (s.0.id().as_deref(), s.0.get()) {
        (Some(cur), Some(w)) if cur == id => return w,
        // made unnamed (a view came first): it takes the first id it hears
        (Some(""), Some(w)) => {
            s.0.put(id, w.clone());
            return w;
        }
        _ => {}
    }
    let w = new_watch(app);
    if let Some(old) = s.0.put(id, w.clone()) {
        tauri::async_runtime::spawn_blocking(move || old.close());
    }
    w
}

#[tauri::command]
pub async fn screen_watch_answer(app: AppHandle, s: State<'_, Screen>, sdp: String, id: Option<String>) -> Result<String, String> {
    let w = watch(&app, &s, &id.unwrap_or_default());
    w.answer(sdp).await
}

/// Async + spawn_blocking: libwebrtc's close blocks, and a sync command runs on the main thread
/// (the whole window froze while it waited).
#[tauri::command]
pub async fn screen_watch_close(s: State<'_, Screen>, id: Option<String>) -> Result<(), String> {
    let w = s.0.take(id.as_deref());
    if let Some(w) = w {
        tauri::async_runtime::spawn_blocking(move || w.close()).await.map_err(|e| e.to_string())?;
    }
    Ok(())
}

#[tauri::command]
pub fn screen_view(app: AppHandle, s: State<'_, Screen>, token: String, max_w: u32, max_h: u32, channel: Channel<InvokeResponseBody>) {
    // The current watch (made here if a view comes first; its answer then names the id).
    let id = s.0.id().unwrap_or_default();
    let w = watch(&app, &s, &id);
    w.view(&token, max_w, max_h, Arc::new(move |bytes| {
        let _ = channel.send(InvokeResponseBody::Raw(bytes));
    }));
}

#[tauri::command]
pub fn screen_resize(s: State<'_, Screen>, token: String, max_w: u32, max_h: u32) {
    s.0.with(|w| if let Some(w) = w {
        w.resize(&token, max_w, max_h);
    });
}

#[tauri::command]
pub fn screen_unview(s: State<'_, Screen>, token: String) {
    s.0.with(|w| if let Some(w) = w {
        w.unview(&token);
    });
}

#[tauri::command]
pub fn screen_ack(s: State<'_, Screen>, token: String) {
    s.0.with(|w| if let Some(w) = w {
        w.ack(&token);
    });
}

#[tauri::command]
pub fn screen_watch_stats(s: State<'_, Screen>, token: String) -> StreamStats {
    s.0.with(|w| w.map(|w| w.stats(&token)).unwrap_or_default())
}

// ---- Sharing (voice-core/src/share.rs): our own picker on Windows/X11, the portal on Wayland ----
use decibel_voice_core::share::{self, ScreenShare, ShareQuality, ShareSource, ShareStats, SourceInfo};

#[derive(Default)]
pub struct Share(crate::slot::Slot<ScreenShare>);

/// The picker's list: { portal: true } under Wayland (the system asks), else screens + windows.
#[tauri::command]
pub async fn share_sources(thumbs: bool) -> Result<serde_json::Value, String> {
    if share::needs_portal() {
        return Ok(serde_json::json!({ "portal": true, "sources": [] }));
    }
    let list: Vec<SourceInfo> = tauri::async_runtime::spawn_blocking(move || share::sources(thumbs)).await.map_err(|e| e.to_string())?;
    Ok(serde_json::json!({ "portal": false, "sources": list }))
}

/// Start sharing and answer the relay's upload offer. Emits `screen-share-ended` (reason) if the
/// source goes away by itself.
#[tauri::command]
pub async fn share_start(app: AppHandle, s: State<'_, Share>, source: ShareSource, quality: ShareQuality, offer: String, sound_app: Option<String>, id: Option<String>) -> Result<String, String> {
    let old = s.0.take(None);
    if let Some(old) = old {
        tauri::async_runtime::spawn_blocking(move || old.stop()).await.map_err(|e| e.to_string())?;
    }
    let app2 = app.clone();
    let (sh, answer) = ScreenShare::start(source, quality, offer, sound_app, Arc::new(move |why| {
        let _ = app2.emit("screen-share-ended", why);
    }))
    .await?;
    if let Some(prev) = s.0.put(&id.unwrap_or_default(), sh) {
        tauri::async_runtime::spawn_blocking(move || prev.stop());
    }
    Ok(answer)
}

/// Apps playing sound right now, for 'Sound from' when sharing (Linux, PipeWire); available = can capture at all.
#[tauri::command]
pub async fn share_audio_apps() -> serde_json::Value {
    tauri::async_runtime::spawn_blocking(|| {
        let ok = decibel_voice_core::appaudio::available();
        serde_json::json!({ "available": ok, "apps": if ok { decibel_voice_core::appaudio::apps() } else { vec![] } })
    })
    .await
    .unwrap_or_else(|_| serde_json::json!({ "available": false, "apps": [] }))
}

#[tauri::command]
pub async fn share_stop(s: State<'_, Share>, id: Option<String>) -> Result<(), String> {
    let sh = s.0.take(id.as_deref());
    if let Some(sh) = sh {
        tauri::async_runtime::spawn_blocking(move || sh.stop()).await.map_err(|e| e.to_string())?;
    }
    Ok(())
}

#[tauri::command]
pub fn share_stats(s: State<'_, Share>) -> ShareStats {
    s.0.with(|sh| sh.map(|sh| sh.stats()).unwrap_or_default())
}

/// My own share, shown to me (frames like screen_view; ack each one).
#[tauri::command]
pub fn share_preview(s: State<'_, Share>, max_w: u32, max_h: u32, channel: Channel<InvokeResponseBody>) {
    s.0.with(|sh| if let Some(sh) = sh {
        sh.preview(max_w, max_h, Arc::new(move |bytes| {
            let _ = channel.send(InvokeResponseBody::Raw(bytes));
        }));
    });
}

#[tauri::command]
pub fn share_preview_ack(s: State<'_, Share>) {
    s.0.with(|sh| if let Some(sh) = sh {
        sh.preview_ack();
    });
}

#[tauri::command]
pub fn share_unpreview(s: State<'_, Share>) {
    s.0.with(|sh| if let Some(sh) = sh {
        sh.unpreview();
    });
}
