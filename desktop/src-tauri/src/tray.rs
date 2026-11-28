//! System tray (like Discord): shows your voice state in the icon, a menu with mute/deafen/leave,
//! and "Quit Decibel" to really exit. The window's close button hides to the tray (setting).
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Mutex;
use tauri::image::Image;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIcon, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Emitter, Manager, Runtime, State};

pub struct Tray {
    icon: Mutex<Option<TrayIcon>>,
    status: Mutex<Option<MenuItem<tauri::Wry>>>,
    mute: Mutex<Option<MenuItem<tauri::Wry>>>,
    deafen: Mutex<Option<MenuItem<tauri::Wry>>>,
    leave: Mutex<Option<MenuItem<tauri::Wry>>>,
    /// Close button hides to the tray instead of quitting.
    pub close_to_tray: AtomicBool,
    /// Current voice state icon name and unread count (the icon combines both).
    state: Mutex<String>,
    count: Mutex<u32>,
}

impl Default for Tray {
    fn default() -> Self {
        Tray { icon: Mutex::new(None), status: Mutex::new(None), mute: Mutex::new(None), deafen: Mutex::new(None), leave: Mutex::new(None), close_to_tray: AtomicBool::new(true), state: Mutex::new("idle".into()), count: Mutex::new(0) }
    }
}

fn icon_bytes(state: &str) -> &'static [u8] {
    match state {
        "voice" => include_bytes!("../icons/tray/voice-64.png"),
        "talking" => include_bytes!("../icons/tray/talking-64.png"),
        "muted" => include_bytes!("../icons/tray/muted-64.png"),
        "deafened" => include_bytes!("../icons/tray/deafened-64.png"),
        _ => include_bytes!("../icons/tray/idle-64.png"),
    }
}

fn count_bytes(n: u32) -> Option<(&'static [u8], &'static [u8])> {
    Some(match n {
        0 => return None,
        1 => (include_bytes!("../icons/tray/count-1-64.png"), include_bytes!("../icons/tray/overlay-1-32.png")),
        2 => (include_bytes!("../icons/tray/count-2-64.png"), include_bytes!("../icons/tray/overlay-2-32.png")),
        3 => (include_bytes!("../icons/tray/count-3-64.png"), include_bytes!("../icons/tray/overlay-3-32.png")),
        4 => (include_bytes!("../icons/tray/count-4-64.png"), include_bytes!("../icons/tray/overlay-4-32.png")),
        5 => (include_bytes!("../icons/tray/count-5-64.png"), include_bytes!("../icons/tray/overlay-5-32.png")),
        6 => (include_bytes!("../icons/tray/count-6-64.png"), include_bytes!("../icons/tray/overlay-6-32.png")),
        7 => (include_bytes!("../icons/tray/count-7-64.png"), include_bytes!("../icons/tray/overlay-7-32.png")),
        8 => (include_bytes!("../icons/tray/count-8-64.png"), include_bytes!("../icons/tray/overlay-8-32.png")),
        9 => (include_bytes!("../icons/tray/count-9-64.png"), include_bytes!("../icons/tray/overlay-9-32.png")),
        _ => (include_bytes!("../icons/tray/count-plus-64.png"), include_bytes!("../icons/tray/overlay-plus-32.png")),
    })
}

/// Alpha-blends `top` over `base` (same size, straight RGBA).
fn composite(base: &[u8], top: &[u8]) -> Vec<u8> {
    let mut out = base.to_vec();
    for (o, t) in out.chunks_exact_mut(4).zip(top.chunks_exact(4)) {
        let a = t[3] as u32;
        if a == 0 {
            continue;
        }
        let ob = o[3] as u32;
        let oa = a + ob * (255 - a) / 255;
        for c in 0..3 {
            o[c] = ((t[c] as u32 * a + o[c] as u32 * ob * (255 - a) / 255) / oa.max(1)) as u8;
        }
        o[3] = oa as u8;
    }
    out
}

/// The tray icon for a voice state with the unread count badge on top.
fn tray_image(state: &str, count: u32) -> Result<Image<'static>, String> {
    let base = Image::from_bytes(icon_bytes(state)).map_err(|e| e.to_string())?;
    let Some((badge, _)) = count_bytes(count) else { return Ok(base.to_owned()) };
    let top = Image::from_bytes(badge).map_err(|e| e.to_string())?;
    if top.width() != base.width() || top.height() != base.height() {
        return Ok(base.to_owned());
    }
    Ok(Image::new_owned(composite(base.rgba(), top.rgba()), base.width(), base.height()))
}

/// Unread count on the app icon (Dev News wish): tray badge everywhere, taskbar overlay on Windows,
/// launcher badge where the Linux desktop supports it. 0 clears it.
#[tauri::command]
pub fn tray_set_badge(app: AppHandle, t: State<Tray>, count: u32) -> Result<(), String> {
    *t.count.lock().unwrap() = count;
    let state = t.state.lock().unwrap().clone();
    if let Some(icon) = t.icon.lock().unwrap().as_ref() {
        icon.set_icon(Some(tray_image(&state, count)?)).map_err(|e| e.to_string())?;
    }
    if let Some(w) = app.get_webview_window("main") {
        #[cfg(windows)]
        {
            let ov = match count_bytes(count) {
                Some((_, o)) => Some(Image::from_bytes(o).map_err(|e| e.to_string())?),
                None => None,
            };
            let _ = w.set_overlay_icon(ov);
        }
        #[cfg(not(windows))]
        {
            let _ = w.set_badge_count(if count == 0 { None } else { Some(count as i64) });
        }
    }
    Ok(())
}

pub fn show_main<R: Runtime>(app: &AppHandle<R>) {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.show();
        let _ = w.unminimize();
        let _ = w.set_focus();
    }
}

pub fn setup(app: &AppHandle) -> tauri::Result<()> {
    let open = MenuItem::with_id(app, "open", "Open Decibel", true, None::<&str>)?;
    let status = MenuItem::with_id(app, "status", "Not in voice", false, None::<&str>)?;
    let mute = MenuItem::with_id(app, "mute", "Mute", true, None::<&str>)?;
    let deafen = MenuItem::with_id(app, "deafen", "Deafen", true, None::<&str>)?;
    let leave = MenuItem::with_id(app, "leave", "Leave voice", false, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", "Quit Decibel", true, None::<&str>)?;
    let sep = || PredefinedMenuItem::separator(app);
    let menu = Menu::with_items(app, &[&open, &sep()?, &status, &mute, &deafen, &leave, &sep()?, &quit])?;
    let icon = TrayIconBuilder::with_id("decibel")
        .icon(Image::from_bytes(icon_bytes("idle"))?)
        .tooltip("Decibel")
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, ev| match ev.id().as_ref() {
            "open" => show_main(app),
            "quit" => quit_cleanly(app),
            a @ ("mute" | "deafen" | "leave") => {
                let _ = app.emit("tray-action", a);
            }
            _ => {}
        })
        .on_tray_icon_event(|tray, ev| {
            if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = ev {
                show_main(tray.app_handle());
            }
        })
        .build(app)?;
    let t = app.state::<Tray>();
    *t.icon.lock().unwrap() = Some(icon);
    *t.status.lock().unwrap() = Some(status);
    *t.mute.lock().unwrap() = Some(mute);
    *t.deafen.lock().unwrap() = Some(deafen);
    *t.leave.lock().unwrap() = Some(leave);
    Ok(())
}

/// Update the tray from the app: state = idle | voice | talking | muted | deafened.
#[tauri::command]
pub fn tray_set_state(t: State<Tray>, state: String, tooltip: String, in_voice: bool, muted: bool, deafened: bool) -> Result<(), String> {
    *t.state.lock().unwrap() = state.clone();
    let count = *t.count.lock().unwrap();
    if let Some(icon) = t.icon.lock().unwrap().as_ref() {
        icon.set_icon(Some(tray_image(&state, count)?)).map_err(|e| e.to_string())?;
        let _ = icon.set_tooltip(Some(&tooltip));
    }
    if let Some(m) = t.status.lock().unwrap().as_ref() {
        let _ = m.set_text(if tooltip.len() > 60 { &tooltip[..60] } else { &tooltip });
    }
    if let Some(m) = t.mute.lock().unwrap().as_ref() {
        let _ = m.set_text(if muted { "Unmute" } else { "Mute" });
    }
    if let Some(m) = t.deafen.lock().unwrap().as_ref() {
        let _ = m.set_text(if deafened { "Undeafen" } else { "Deafen" });
    }
    if let Some(m) = t.leave.lock().unwrap().as_ref() {
        let _ = m.set_enabled(in_voice);
    }
    Ok(())
}

#[tauri::command]
pub fn tray_set_close_to_tray(t: State<Tray>, on: bool) {
    t.close_to_tray.store(on, Ordering::Relaxed);
}

/// Quit for real (from the app's own menu or title bar): first let the webview leave voice properly
/// (otherwise the server keeps you "in voice" for its reconnect grace), then exit. The webview answers
/// with `app_exit_now`; if it doesn't within 1.5 s, exit anyway.
#[tauri::command]
pub fn app_quit(app: AppHandle) {
    quit_cleanly(&app);
}

pub fn quit_cleanly(app: &AppHandle) {
    let _ = app.emit("app-quit", ());
    let a = app.clone();
    std::thread::spawn(move || {
        std::thread::sleep(std::time::Duration::from_millis(1500));
        a.exit(0);
    });
}

#[tauri::command]
pub fn app_exit_now(app: AppHandle) {
    app.exit(0);
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn badge_composites_over_every_state() {
        for st in ["idle", "voice", "talking", "muted", "deafened"] {
            let plain = tray_image(st, 0).unwrap();
            let with = tray_image(st, 3).unwrap();
            assert_eq!((plain.width(), plain.height()), (with.width(), with.height()));
            assert_ne!(plain.rgba(), with.rgba(), "badge must change the {st} icon");
            assert!(tray_image(st, 250).is_ok());
        }
    }
    #[test]
    fn composite_blends() {
        let base = [0u8, 0, 0, 255];
        assert_eq!(composite(&base, &[200, 100, 50, 255]), vec![200, 100, 50, 255]);
        assert_eq!(composite(&base, &[200, 100, 50, 0]), vec![0, 0, 0, 255]);
        let half = composite(&base, &[200, 0, 0, 128]);
        assert!(half[0] > 90 && half[0] < 110 && half[3] == 255);
    }
}
