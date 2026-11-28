//! The sound of one app, for screen share in the Linux app (PipeWire).
//!
//! `apps()` lists the apps that play sound right now (pw-dump: output streams, not our own);
//! `AppCapture` records every output stream of the picked app with pw-record and mixes them into
//! 10 ms stereo frames. Only single apps: capturing the whole computer would send the voice chat
//! back to everyone. New streams of the app (a browser tab starting a video) join within ~2 s.
use crate::dsp::{Mixer, FRAME, RATE};
use parking_lot::Mutex;
use serde::Serialize;
use std::collections::HashMap;
use std::io::Read;
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;
use std::time::{Duration, Instant};

#[derive(Serialize, Clone, Debug, PartialEq)]
pub struct AudioApp {
    /// What identifies the app across its streams (the program, else the app name).
    pub key: String,
    /// Shown in the picker.
    pub name: String,
}

#[derive(Debug, PartialEq)]
struct Stream {
    serial: u64,
    key: String,
    name: String,
}

/// Whether this system can capture app sound (PipeWire's tools are installed).
pub fn available() -> bool {
    cfg!(target_os = "linux") && which("pw-record") && which("pw-dump")
}

/// A system tool, run without the AppImage's library paths (its bundled libraries can break system programs).
fn sys(bin: &str) -> Command {
    let mut c = Command::new(bin);
    if std::env::var_os("APPIMAGE").is_some() || std::env::var_os("APPDIR").is_some() {
        for v in ["LD_LIBRARY_PATH", "LD_PRELOAD", "GST_PLUGIN_PATH", "GST_PLUGIN_SYSTEM_PATH", "GST_PLUGIN_SYSTEM_PATH_1_0", "GST_PLUGIN_SCANNER", "GIO_MODULE_DIR", "GDK_PIXBUF_MODULE_FILE", "PYTHONHOME", "PYTHONPATH"] {
            c.env_remove(v);
        }
    }
    c
}

fn which(bin: &str) -> bool {
    std::env::var_os("PATH").is_some_and(|p| std::env::split_paths(&p).any(|d| d.join(bin).is_file()))
}

/// Apps that play sound right now (one entry per app), without Decibel itself.
pub fn apps() -> Vec<AudioApp> {
    let mut out: Vec<AudioApp> = Vec::new();
    for s in streams() {
        if !out.iter().any(|a| a.key == s.key) {
            out.push(AudioApp { key: s.key, name: s.name });
        }
    }
    out.sort_by(|a, b| a.name.to_lowercase().cmp(&b.name.to_lowercase()));
    out
}

fn streams() -> Vec<Stream> {
    if !available() {
        return vec![];
    }
    let Ok(o) = sys("pw-dump").stdin(Stdio::null()).stderr(Stdio::null()).output() else { return vec![] };
    parse_streams(&String::from_utf8_lossy(&o.stdout), std::process::id())
}

/// Output streams from pw-dump's JSON, leaving out the ones of process `own_pid` (us).
fn parse_streams(json: &str, own_pid: u32) -> Vec<Stream> {
    let Ok(v) = serde_json::from_str::<serde_json::Value>(json) else { return vec![] };
    let mut out = vec![];
    for o in v.as_array().into_iter().flatten() {
        let p = &o["info"]["props"];
        if p["media.class"] != "Stream/Output/Audio" {
            continue;
        }
        let pid = p["application.process.id"].as_u64().or_else(|| p["application.process.id"].as_str().and_then(|s| s.parse().ok()));
        if pid == Some(own_pid as u64) {
            continue;
        }
        let serial = p["object.serial"].as_u64().or_else(|| p["object.serial"].as_str().and_then(|s| s.parse().ok()));
        let Some(serial) = serial else { continue };
        let bin = p["application.process.binary"].as_str().unwrap_or("").trim();
        let app = p["application.name"].as_str().unwrap_or("").trim();
        let key = if !bin.is_empty() { bin } else { app };
        if key.is_empty() {
            continue;
        }
        let name = if !app.is_empty() { app } else { bin };
        out.push(Stream { serial, key: key.to_string(), name: name.to_string() });
    }
    out
}

/// One running capture of an app's sound; stops when dropped.
pub struct AppCapture {
    stop: Arc<AtomicBool>,
}

impl AppCapture {
    /// Start capturing app `key`; `on_frame` gets 10 ms of interleaved stereo i16 (silence while the app is quiet).
    pub fn start(key: String, on_frame: Arc<dyn Fn(&[i16]) + Send + Sync>) -> Result<Self, String> {
        if !available() {
            return Err("Sharing app sound needs PipeWire (pw-record).".into());
        }
        let stop = Arc::new(AtomicBool::new(false));
        let mixer = Arc::new(Mutex::new(Mixer::new(300)));
        {
            let (stop, mixer) = (stop.clone(), mixer.clone());
            std::thread::Builder::new().name("decibel-appaudio-scan".into()).spawn(move || scan_loop(key, stop, mixer)).map_err(|e| e.to_string())?;
        }
        {
            let (stop, mixer) = (stop.clone(), mixer.clone());
            std::thread::Builder::new()
                .name("decibel-appaudio".into())
                .spawn(move || {
                    let mut frame = [0i16; FRAME * 2];
                    let mut next = Instant::now();
                    while !stop.load(Ordering::Relaxed) {
                        next += Duration::from_millis(10);
                        let now = Instant::now();
                        if next > now {
                            std::thread::sleep(next - now);
                        } else if now - next > Duration::from_millis(100) {
                            next = now; // fell far behind (suspend): don't burst
                        }
                        mixer.lock().mix(&mut frame);
                        on_frame(&frame);
                    }
                })
                .map_err(|e| e.to_string())?;
        }
        Ok(AppCapture { stop })
    }
}

impl Drop for AppCapture {
    fn drop(&mut self) {
        self.stop.store(true, Ordering::Release);
    }
}

struct Rec {
    child: Child,
    alive: Arc<AtomicBool>,
}

/// Every 2 s: start pw-record for new streams of the app, drop the ones that ended.
fn scan_loop(key: String, stop: Arc<AtomicBool>, mixer: Arc<Mutex<Mixer>>) {
    let mut recs: HashMap<u64, Rec> = HashMap::new();
    while !stop.load(Ordering::Relaxed) {
        let now: Vec<u64> = streams().into_iter().filter(|s| s.key == key).map(|s| s.serial).collect();
        recs.retain(|serial, r| {
            let keep = now.contains(serial) && r.alive.load(Ordering::Relaxed);
            if !keep {
                let _ = r.child.kill();
                let _ = r.child.wait();
                mixer.lock().remove(&serial.to_string());
            }
            keep
        });
        for serial in now {
            if recs.contains_key(&serial) {
                continue;
            }
            if let Some(r) = record(serial, mixer.clone()) {
                recs.insert(serial, r);
            }
        }
        for _ in 0..20 {
            if stop.load(Ordering::Relaxed) {
                break;
            }
            std::thread::sleep(Duration::from_millis(100));
        }
    }
    for (serial, mut r) in recs {
        let _ = r.child.kill();
        let _ = r.child.wait();
        mixer.lock().remove(&serial.to_string());
    }
}

fn record(serial: u64, mixer: Arc<Mutex<Mixer>>) -> Option<Rec> {
    let mut child = sys("pw-record")
        .args(["--target", &serial.to_string(), "--format", "s16", "--rate", &RATE.to_string(), "--channels", "2", "-P", "node.dont-reconnect=true", "-"])
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let mut out = child.stdout.take()?;
    let alive = Arc::new(AtomicBool::new(true));
    let a2 = alive.clone();
    let tok = serial.to_string();
    std::thread::Builder::new()
        .name("decibel-pw-record".into())
        .spawn(move || {
            let mut buf = [0u8; FRAME * 4];
            let mut have = 0usize;
            loop {
                match out.read(&mut buf[have..]) {
                    Ok(0) | Err(_) => break,
                    Ok(n) => have += n,
                }
                let whole = have / 4 * 4;
                if whole > 0 {
                    let s: Vec<i16> = buf[..whole].chunks_exact(2).map(|b| i16::from_le_bytes([b[0], b[1]])).collect();
                    mixer.lock().push(&tok, &s);
                    buf.copy_within(whole..have, 0);
                    have -= whole;
                }
            }
            a2.store(false, Ordering::Release);
        })
        .ok()?;
    Some(Rec { child, alive })
}

#[cfg(test)]
mod tests {
    use super::*;

    const DUMP: &str = r#"[
      {"id":40,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Audio/Sink","object.serial":40,"node.name":"speakers"}}},
      {"id":81,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Stream/Output/Audio","object.serial":181,"application.name":"Firefox","application.process.binary":"firefox","application.process.id":500}}},
      {"id":82,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Stream/Output/Audio","object.serial":"182","application.name":"Firefox","application.process.binary":"firefox","application.process.id":"500"}}},
      {"id":83,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Stream/Output/Audio","object.serial":183,"application.name":"ALSA plug-in [decibel-desktop]","application.process.binary":"decibel-desktop","application.process.id":77}}},
      {"id":84,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Stream/Input/Audio","object.serial":184,"application.name":"Recorder","application.process.id":600}}},
      {"id":85,"type":"PipeWire:Interface:Node","info":{"props":{"media.class":"Stream/Output/Audio","object.serial":185,"application.name":"pw-play","application.process.id":700}}}
    ]"#;

    #[test]
    fn lists_output_streams_without_ours() {
        let s = parse_streams(DUMP, 77);
        assert_eq!(s.iter().map(|s| s.serial).collect::<Vec<_>>(), vec![181, 182, 185]);
        assert_eq!(s[0].key, "firefox");
        assert_eq!(s[0].name, "Firefox");
        assert_eq!(s[2].key, "pw-play"); // no binary: the app name is the key
    }

    #[test]
    fn bad_json_is_empty() {
        assert!(parse_streams("not json", 1).is_empty());
    }

    /// Plays a tone into a temporary silent sink (nothing audible) and captures it as an app.
    /// Needs PipeWire + pactl: `cargo test appaudio -- --ignored`.
    #[test]
    #[ignore]
    fn captures_a_real_app() {
        let m = Command::new("pactl").args(["load-module", "module-null-sink", "sink_name=decibel_test_null"]).output().unwrap();
        let module = String::from_utf8_lossy(&m.stdout).trim().to_string();
        let wav = std::env::temp_dir().join("decibel-appaudio-tone.wav");
        write_tone(&wav);
        let mut play = Command::new("pw-play").args(["--target", "decibel_test_null"]).arg(&wav).spawn().unwrap();
        std::thread::sleep(Duration::from_millis(600));
        let app = apps().into_iter().find(|a| a.key == "pw-play").expect("pw-play listed");
        let peak = Arc::new(Mutex::new(0i16));
        let p2 = peak.clone();
        let cap = AppCapture::start(app.key, Arc::new(move |f: &[i16]| {
            let m = f.iter().map(|s| s.saturating_abs()).max().unwrap_or(0);
            let mut p = p2.lock();
            *p = (*p).max(m);
        }))
        .unwrap();
        std::thread::sleep(Duration::from_millis(3000));
        drop(cap);
        let _ = play.kill();
        let _ = Command::new("pactl").args(["unload-module", &module]).status();
        assert!(*peak.lock() > 4000, "peak {}", *peak.lock());
    }

    fn write_tone(p: &std::path::Path) {
        let n = 48000 * 8;
        let mut b = Vec::with_capacity(44 + n * 4);
        let w = |b: &mut Vec<u8>, s: &[u8]| b.extend_from_slice(s);
        w(&mut b, b"RIFF");
        w(&mut b, &((36 + n * 4) as u32).to_le_bytes());
        w(&mut b, b"WAVEfmt ");
        w(&mut b, &16u32.to_le_bytes());
        w(&mut b, &1u16.to_le_bytes());
        w(&mut b, &2u16.to_le_bytes());
        w(&mut b, &48000u32.to_le_bytes());
        w(&mut b, &(48000u32 * 4).to_le_bytes());
        w(&mut b, &4u16.to_le_bytes());
        w(&mut b, &16u16.to_le_bytes());
        w(&mut b, b"data");
        w(&mut b, &((n * 4) as u32).to_le_bytes());
        for i in 0..n {
            let v = ((i as f32 * 2.0 * std::f32::consts::PI * 440.0 / 48000.0).sin() * 8000.0) as i16;
            w(&mut b, &v.to_le_bytes());
            w(&mut b, &v.to_le_bytes());
        }
        std::fs::write(p, b).unwrap();
    }
}
