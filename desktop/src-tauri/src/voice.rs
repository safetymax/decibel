//! Tauri commands for native voice (desktop/voice-core). Signaling stays in the webview's
//! chat connection; these commands only answer offers and control audio.
use decibel_voice_core::{devices, Engine, Event, Options, Output, Stats};
use std::sync::{Arc, Mutex};
use tauri::{AppHandle, Emitter, State};
use tauri_plugin_global_shortcut::{GlobalShortcutExt, Shortcut, ShortcutState};

#[derive(Default)]
pub struct Voice {
    /// The call's engine under the id the webview's engine object gave it (see slot.rs).
    call: crate::slot::Slot<Arc<Engine>>,
    test: Mutex<Option<Engine>>,
    ptt: Mutex<Option<Shortcut>>,
}

fn emitter(app: &AppHandle) -> decibel_voice_core::Emit {
    let app = app.clone();
    Arc::new(move |e| match e {
        Event::Level(db) => { let _ = app.emit("voice-level", serde_json::json!({ "db": db })); }
        Event::Failed(why) => { let _ = app.emit("voice-failed", serde_json::json!({ "why": why })); }
        Event::Gate(open) => { let _ = app.emit("voice-gate", serde_json::json!({ "open": open })); }
        Event::Notice(text) => { let _ = app.emit("voice-notice", serde_json::json!({ "text": text })); }
    })
}

impl Voice {
    /// The engine of the voice call, if in one (screen share sound plays through it).
    pub fn engine(&self) -> Option<Arc<Engine>> {
        self.call.get()
    }
}

fn call(v: &State<Voice>) -> Result<Arc<Engine>, String> {
    v.call.get().ok_or_else(|| "not in voice".into())
}

// Opening/closing audio devices can block for seconds (a device that went away, a busy driver).
// Tauri runs plain commands on the main thread, which froze the whole window; these run in
// spawn_blocking instead.
#[tauri::command]
pub async fn voice_open(app: AppHandle, v: State<'_, Voice>, opts: Options, id: Option<String>) -> Result<(), String> {
    let test = v.test.lock().unwrap().take();
    let old = v.call.take(None);
    let em = emitter(&app);
    let e = tauri::async_runtime::spawn_blocking(move || {
        drop(test);
        if let Some(old) = old {
            old.close();
        }
        Engine::new(opts, em, Output::Device)
    }).await.map_err(|e| e.to_string())??;
    // Another open may have finished meanwhile: the newest one wins, the other is closed.
    if let Some(prev) = v.call.put(&id.unwrap_or_default(), Arc::new(e)) {
        tauri::async_runtime::spawn_blocking(move || prev.close());
    }
    Ok(())
}

#[tauri::command]
pub async fn voice_answer(v: State<'_, Voice>, sdp: String) -> Result<String, String> {
    let e = call(&v)?;
    e.answer(sdp).await
}

#[tauri::command]
pub fn voice_set_transmit(v: State<Voice>, on: bool) -> Result<(), String> {
    call(&v)?.set_transmit(on);
    Ok(())
}

/// Gate mode: "open", "closed" or "vad" (voice activity with a threshold in dBFS, decided in Rust).
#[tauri::command]
pub fn voice_set_gate(v: State<Voice>, mode: String, threshold_db: f32) -> Result<(), String> {
    let m = match mode.as_str() {
        "open" => decibel_voice_core::dsp::GateMode::Open,
        "vad" => decibel_voice_core::dsp::GateMode::Vad { threshold_db },
        _ => decibel_voice_core::dsp::GateMode::Closed,
    };
    call(&v)?.set_gate(m);
    Ok(())
}

#[tauri::command]
pub fn voice_set_deafened(v: State<Voice>, on: bool) -> Result<(), String> {
    call(&v)?.set_deafened(on);
    Ok(())
}

/// Voice clips (desktop app): keep the last `secs` seconds of the people who allow it; None = stop + forget.
#[tauri::command]
pub fn voice_clip_keep(v: State<Voice>, secs: Option<u32>) -> Result<(), String> {
    call(&v)?.clip_keep(secs);
    Ok(())
}

#[tauri::command]
pub fn voice_clip_allow(v: State<Voice>, tokens: Vec<String>) -> Result<(), String> {
    call(&v)?.clip_allow(tokens);
    Ok(())
}

/// Saves the kept voice clip as a WAV file in Downloads; returns the path.
#[tauri::command]
pub async fn voice_clip_save(app: AppHandle, v: State<'_, Voice>, name: String) -> Result<String, String> {
    use tauri::Manager;
    let e = call(&v)?;
    let wav = tauri::async_runtime::spawn_blocking(move || e.clip_wav()).await.map_err(|e| e.to_string())?;
    if wav.len() <= 44 {
        return Err("Nothing kept yet.".into());
    }
    let dir = app.path().download_dir().map_err(|e| e.to_string())?;
    let path = crate::unique_path(&dir, &crate::safe_file_name(&name));
    std::fs::write(&path, wav).map_err(|e| e.to_string())?;
    Ok(path.to_string_lossy().into_owned())
}

#[tauri::command]
pub fn voice_set_volume(v: State<Voice>, token: String, gain: f32) -> Result<(), String> {
    call(&v)?.set_volume(&token, gain);
    Ok(())
}

#[tauri::command]
pub async fn voice_update(v: State<'_, Voice>, opts: Options) -> Result<(), String> {
    let e = call(&v)?;
    tauri::async_runtime::spawn_blocking(move || e.update(opts)).await.map_err(|e| e.to_string())?
}

#[tauri::command]
pub async fn voice_stats(v: State<'_, Voice>) -> Result<Stats, String> {
    let e = call(&v)?;
    Ok(e.stats().await)
}

#[tauri::command]
pub async fn voice_close(v: State<'_, Voice>, id: Option<String>) -> Result<(), String> {
    // Only the engine this close was meant for: a late close must not end a newer call.
    let e = v.call.take(id.as_deref());
    if let Some(e) = e {
        tauri::async_runtime::spawn_blocking(move || e.close()).await.map_err(|e| e.to_string())?;
    }
    Ok(())
}

#[tauri::command]
pub async fn voice_devices() -> Result<decibel_voice_core::audio::Devices, String> {
    tauri::async_runtime::spawn_blocking(devices).await.map_err(|e| e.to_string())
}

/// Mic test outside a call: level events only.
#[tauri::command]
pub async fn voice_mic_test(app: AppHandle, v: State<'_, Voice>, opts: Options, on: bool) -> Result<(), String> {
    let old = v.test.lock().unwrap().take();
    let em = emitter(&app);
    let e = tauri::async_runtime::spawn_blocking(move || {
        drop(old);
        if on { Engine::new(opts, em, Output::None).map(Some) } else { Ok(None) }
    }).await.map_err(|e| e.to_string())??;
    *v.test.lock().unwrap() = e;
    Ok(())
}

/// "wayland", "x11", "windows", ... (global key grabs don't work for apps on Wayland).
#[tauri::command]
pub fn voice_session_type() -> String {
    if cfg!(target_os = "linux") {
        std::env::var("XDG_SESSION_TYPE").unwrap_or_default().to_lowercase()
    } else {
        std::env::consts::OS.to_string()
    }
}

/// Register (or clear, with an empty key) the global push-to-talk key; emits "voice-ptt" {down}.
#[tauri::command]
pub fn voice_ptt_set(app: AppHandle, v: State<Voice>, key: String) -> Result<bool, String> {
    let gs = app.global_shortcut();
    if let Some(old) = v.ptt.lock().unwrap().take() {
        let _ = gs.unregister(old);
    }
    if key.is_empty() {
        return Ok(false);
    }
    let sc: Shortcut = key.parse().map_err(|e| format!("unsupported key {key}: {e}"))?;
    let a = app.clone();
    gs.on_shortcut(sc, move |_app, _sc, ev| {
        let _ = a.emit("voice-ptt", serde_json::json!({ "down": ev.state() == ShortcutState::Pressed }));
    }).map_err(|e| e.to_string())?;
    *v.ptt.lock().unwrap() = Some(sc);
    Ok(true)
}
