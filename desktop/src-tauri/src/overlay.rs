//! Voice overlay: a small always-on-top window that shows who is in your voice channel and who is
//! speaking, for playing games. It is NOT injected into games (anti-cheat safe): it floats above
//! borderless/windowed games. Transparent, no frame, not in the taskbar, and clicks go through it.
//! The main window sends the state with `overlay_update`; the overlay page renders it.
use tauri::{AppHandle, Emitter, Manager, PhysicalPosition, WebviewUrl, WebviewWindowBuilder};

const W: f64 = 260.0;
const H: f64 = 360.0;
const MARGIN: i32 = 16;

/// Show the overlay in a corner ("top-left", "top-right", "bottom-left", "bottom-right").
/// Must be async: creating a window from a sync command deadlocks on Windows (Tauri docs).
#[tauri::command]
pub async fn overlay_show(app: AppHandle, corner: String) -> Result<(), String> {
    let win = match app.get_webview_window("overlay") {
        Some(w) => w,
        None => WebviewWindowBuilder::new(&app, "overlay", WebviewUrl::App("index.html?overlay=1".into()))
            .title("Decibel overlay")
            .inner_size(W, H)
            .decorations(false)
            .transparent(true)
            .shadow(false)
            .always_on_top(true)
            .skip_taskbar(true)
            .resizable(false)
            .focused(false)
            .visible(false)
            .build()
            .map_err(|e| e.to_string())?,
    };
    place(&win, &corner)?;
    let _ = win.set_ignore_cursor_events(true);
    win.show().map_err(|e| e.to_string())?;
    let _ = win.set_always_on_top(true);
    let _ = app.emit_to("overlay", "overlay-corner", corner);
    Ok(())
}

fn place(win: &tauri::WebviewWindow, corner: &str) -> Result<(), String> {
    let Some(m) = win.primary_monitor().map_err(|e| e.to_string())? else { return Ok(()) };
    let area = m.work_area();
    let scale = m.scale_factor();
    let (w, h) = ((W * scale) as i32, (H * scale) as i32);
    let left = area.position.x + MARGIN;
    let right = area.position.x + area.size.width as i32 - w - MARGIN;
    let top = area.position.y + MARGIN;
    let bottom = area.position.y + area.size.height as i32 - h - MARGIN;
    let (x, y) = match corner {
        "top-left" => (left, top),
        "bottom-left" => (left, bottom),
        "bottom-right" => (right, bottom),
        _ => (right, top),
    };
    win.set_position(PhysicalPosition::new(x, y)).map_err(|e| e.to_string())
}

#[tauri::command]
pub fn overlay_hide(app: AppHandle) {
    if let Some(w) = app.get_webview_window("overlay") {
        let _ = w.hide();
    }
}

/// Forward the voice state (JSON from the main window) to the overlay page.
#[tauri::command]
pub fn overlay_update(app: AppHandle, state: serde_json::Value) {
    if app.get_webview_window("overlay").is_some() {
        let _ = app.emit_to("overlay", "overlay-state", state);
    }
}
