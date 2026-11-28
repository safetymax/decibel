//! Hang watchdog: if the main (UI) thread stops answering, write what we know to `hang.log` in the
//! app data folder, so a frozen window leaves evidence (Windows freeze, 2026-11-25). Nothing is sent
//! anywhere; the user can attach the file to a bug report. Settings > About shows where it is.
use std::io::Write;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Mutex;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};
use tauri::{AppHandle, Manager};

/// A stall longer than this is logged once (and again when it ends).
pub const STALL: Duration = Duration::from_secs(8);
const MAX_LOG: u64 = 256 * 1024;

static LAST_CMD: Mutex<(String, u64)> = Mutex::new((String::new(), 0));
static BEAT: AtomicU64 = AtomicU64::new(0);

fn now_ms() -> u64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map(|d| d.as_millis() as u64).unwrap_or(0)
}

/// Called for every command from the page (cheap: one short lock).
pub fn record(cmd: &str) {
    if let Ok(mut g) = LAST_CMD.lock() {
        g.0.clear();
        g.0.push_str(cmd);
        g.1 = now_ms();
    }
}

pub fn log_path(app: &AppHandle) -> Option<std::path::PathBuf> {
    app.path().app_data_dir().ok().map(|d| d.join("hang.log"))
}

/// One log line: when, how long, the last command and how long before the stall it started.
pub fn line(at_ms: u64, stalled: Duration, ended: bool, last: &(String, u64)) -> String {
    let ago = if last.1 == 0 { "never".to_string() } else { format!("{} ms before", at_ms.saturating_sub(last.1)) };
    format!(
        "{} main thread {} {:.1}s; last command: {} ({}); version {}\n",
        at_ms,
        if ended { "recovered after" } else { "stalled for" },
        stalled.as_secs_f32(),
        if last.0.is_empty() { "-" } else { &last.0 },
        ago,
        env!("CARGO_PKG_VERSION")
    )
}

fn write(app: &AppHandle, text: &str) {
    let Some(p) = log_path(app) else { return };
    if let Some(d) = p.parent() {
        let _ = std::fs::create_dir_all(d);
    }
    // Keep it small: start over when it gets big.
    if std::fs::metadata(&p).map(|m| m.len() > MAX_LOG).unwrap_or(false) {
        let _ = std::fs::remove_file(&p);
    }
    if let Ok(mut f) = std::fs::OpenOptions::new().create(true).append(true).open(&p) {
        let _ = f.write_all(text.as_bytes());
    }
    eprint!("hang: {text}");
}

/// Starts the watchdog thread: every second it asks the main thread to bump a counter.
pub fn start(app: AppHandle) {
    std::thread::Builder::new()
        .name("hang-watchdog".into())
        .spawn(move || {
            let mut seen = 0u64;
            let mut since = Instant::now();
            let mut logged = false;
            loop {
                let a = app.clone();
                let _ = app.run_on_main_thread(move || {
                    let _ = a; // keep the handle alive in the closure
                    BEAT.fetch_add(1, Ordering::Relaxed);
                });
                std::thread::sleep(Duration::from_secs(1));
                let b = BEAT.load(Ordering::Relaxed);
                if b != seen {
                    if logged {
                        let last = LAST_CMD.lock().map(|g| g.clone()).unwrap_or_default();
                        write(&app, &line(now_ms(), since.elapsed(), true, &last));
                    }
                    seen = b;
                    since = Instant::now();
                    logged = false;
                } else if !logged && since.elapsed() >= STALL {
                    let last = LAST_CMD.lock().map(|g| g.clone()).unwrap_or_default();
                    write(&app, &line(now_ms(), since.elapsed(), false, &last));
                    logged = true;
                }
            }
        })
        .ok();
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn line_names_the_last_command() {
        let l = line(10_000, Duration::from_secs(9), false, &("overlay_show".into(), 9_500));
        assert!(l.contains("stalled for 9.0s"), "{l}");
        assert!(l.contains("overlay_show (500 ms before)"), "{l}");
        let r = line(10_000, Duration::from_secs(12), true, &(String::new(), 0));
        assert!(r.contains("recovered after 12.0s") && r.contains("- (never)"), "{r}");
    }
}
