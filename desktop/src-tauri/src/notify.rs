//! Native notifications. Windows: our own toast with a registered app id (so Windows shows it even
//! without a Start Menu shortcut), errors reported back, a click opens the app and tells the client
//! which notification it was. Elsewhere: tauri-plugin-notification.
//! Toasts are silent: the client plays its own soft sound when the user wants one.

#[cfg_attr(not(windows), allow(dead_code))]
pub const APP_ID: &str = "app.decibel.desktop";

/// Windows only shows toasts for app ids it knows: a Start Menu shortcut carrying the id (the
/// installer makes one) or this registry entry, which also gives the toast our name and icon.
#[cfg(windows)]
pub fn register(app: &tauri::AppHandle) -> Result<(), String> {
    use tauri::Manager;
    use winreg::{enums::HKEY_CURRENT_USER, RegKey};
    let dir = app.path().app_local_data_dir().map_err(|e| e.to_string())?;
    std::fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    let icon = dir.join("notify-icon.png");
    std::fs::write(&icon, include_bytes!("../icons/128x128.png")).map_err(|e| e.to_string())?;
    let (k, _) = RegKey::predef(HKEY_CURRENT_USER)
        .create_subkey(format!("Software\\Classes\\AppUserModelId\\{APP_ID}"))
        .map_err(|e| e.to_string())?;
    k.set_value("DisplayName", &"Decibel").map_err(|e| e.to_string())?;
    k.set_value("IconUri", &icon.display().to_string()).map_err(|e| e.to_string())?;
    Ok(())
}

#[cfg(not(windows))]
pub fn register(_app: &tauri::AppHandle) -> Result<(), String> {
    Ok(())
}

/// A notification. `id` comes back in the `notify-click` event when the user clicks it (Windows).
/// Async + spawn_blocking: the WinRT toast call can block, and sync commands run on the main thread.
#[tauri::command]
pub async fn notify(app: tauri::AppHandle, title: String, body: String, id: Option<u32>) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || show(&app, &title, &body, id)).await.map_err(|e| e.to_string())?
}

#[cfg(windows)]
fn show(app: &tauri::AppHandle, title: &str, body: &str, id: Option<u32>) -> Result<(), String> {
    use tauri::{Emitter, Manager};
    use tauri_winrt_notification::Toast;
    let handle = app.clone();
    Toast::new(APP_ID)
        .title(title)
        .text1(body)
        .sound(None)
        .on_activated(move |_| {
            if let Some(w) = handle.get_webview_window("main") {
                let _ = w.show();
                let _ = w.unminimize();
                let _ = w.set_focus();
            }
            if let Some(id) = id {
                let _ = handle.emit("notify-click", id);
            }
            Ok(())
        })
        .show()
        .map_err(|e| format!("Windows refused the notification: {e}"))
}

#[cfg(not(windows))]
fn show(app: &tauri::AppHandle, title: &str, body: &str, _id: Option<u32>) -> Result<(), String> {
    use tauri_plugin_notification::NotificationExt;
    app.notification().builder().title(title).body(body).show().map_err(|e| e.to_string())
}
