//! Microphone and speaker access through cpal (ALSA/PipeWire on Linux, WASAPI on Windows).
//! cpal streams are not Send, so each one lives on its own thread until dropped.
use crate::dsp::{remap, Resampler, RATE};
use cpal::traits::{DeviceTrait, HostTrait, StreamTrait};
use parking_lot::Mutex;
use serde::Serialize;
use std::collections::VecDeque;
use std::sync::mpsc;
use std::sync::Arc;

#[derive(Serialize, Clone, Debug)]
pub struct Device {
    pub id: String,
    pub label: String,
}

#[derive(Serialize, Clone, Debug)]
pub struct Devices {
    pub inputs: Vec<Device>,
    pub outputs: Vec<Device>,
}

pub fn devices() -> Devices {
    let host = cpal::default_host();
    let list = |it: Option<Vec<cpal::Device>>| {
        let mut out: Vec<Device> = vec![];
        for d in it.unwrap_or_default() {
            if let Ok(n) = d.name() {
                if !out.iter().any(|x| x.id == n) {
                    out.push(Device { label: pretty(&n), id: n });
                }
            }
        }
        out
    };
    let keep = |v: Vec<Device>| -> Vec<Device> {
        // Under a sound server (PipeWire/PulseAudio) raw ALSA hardware is owned by the server:
        // opening it hangs or plays nothing. Offer only the server's devices then.
        if cfg!(target_os = "linux") && v.iter().any(|d| d.id == "pulse" || d.id == "pipewire") {
            v.into_iter().filter(|d| is_server_device(&d.id)).collect()
        } else {
            v
        }
    };
    Devices {
        inputs: keep(list(host.input_devices().ok().map(|i| i.collect()))),
        outputs: keep(list(host.output_devices().ok().map(|i| i.collect()))),
    }
}

fn is_server_device(id: &str) -> bool {
    matches!(id, "default" | "pulse" | "pipewire")
}

/// Is a PulseAudio/PipeWire sound server around (Linux)?
fn sound_server() -> bool {
    cfg!(target_os = "linux") && std::env::var_os("XDG_RUNTIME_DIR").map_or(false, |d| {
        let d = std::path::Path::new(&d);
        d.join("pulse/native").exists() || d.join("pipewire-0").exists()
    })
}

/// ALSA names like "sysdefault:CARD=Generic" read badly; keep the readable part.
fn pretty(n: &str) -> String {
    match n {
        "default" => return "System default (ALSA)".into(),
        "pulse" => return "Sound server (PulseAudio / PipeWire)".into(),
        "pipewire" => return "PipeWire (direct)".into(),
        _ => {}
    }
    match n.split_once(":CARD=") {
        Some((kind, card)) => format!("{} ({})", card.split(',').next().unwrap_or(card), kind),
        None => n.to_string(),
    }
}

/// Devices to try, in order: the chosen one, then (on Linux) the sound server, then the default.
/// On PipeWire systems ALSA's "default" can stall and "pipewire" can hang; "pulse" is the most reliable.
fn candidates(id: &str) -> Vec<String> {
    let mut v = vec![];
    // A raw hardware device chosen earlier is skipped under a sound server (it would hang).
    if !id.is_empty() && !(sound_server() && !is_server_device(id)) {
        v.push(id.to_string());
    }
    if cfg!(target_os = "linux") {
        for n in ["pulse", "default"] {
            if !v.iter().any(|x| x == n) {
                v.push(n.to_string());
            }
        }
    } else {
        v.push(String::new());
    }
    v
}

fn find(input: bool, id: &str) -> Option<cpal::Device> {
    let host = cpal::default_host();
    if !id.is_empty() {
        // Exact name only: falling back silently would hide a wrong choice.
        let mut it: Box<dyn Iterator<Item = cpal::Device>> = if input {
            Box::new(host.input_devices().ok()?)
        } else {
            Box::new(host.output_devices().ok()?)
        };
        return it.find(|d| d.name().map(|n| n == id).unwrap_or(false));
    }
    if input { host.default_input_device() } else { host.default_output_device() }
}

/// The device's own format (channels + sample type), at 48 kHz when it supports that (no resampling).
fn pick_config(d: &cpal::Device, input: bool) -> Option<cpal::SupportedStreamConfig> {
    let def = if input { d.default_input_config().ok() } else { d.default_output_config().ok() };
    let ranges: Vec<_> = if input {
        d.supported_input_configs().ok()?.collect()
    } else {
        d.supported_output_configs().ok()?.collect()
    };
    let good = |f: cpal::SampleFormat| matches!(f, cpal::SampleFormat::F32 | cpal::SampleFormat::I16);
    let at48 = |r: &&cpal::SupportedStreamConfigRange| good(r.sample_format()) && r.min_sample_rate().0 <= RATE && r.max_sample_rate().0 >= RATE;
    if let Some(def) = &def {
        if let Some(r) = ranges.iter().filter(at48).find(|r| r.channels() == def.channels() && r.sample_format() == def.sample_format()) {
            return Some(r.clone().with_sample_rate(cpal::SampleRate(RATE)));
        }
        if good(def.sample_format()) {
            return def.clone().into();
        }
    }
    ranges.iter().filter(at48).find(|r| r.channels() <= 2).map(|r| r.clone().with_sample_rate(cpal::SampleRate(RATE))).or(def)
}

/// Keeps a stream thread alive; dropping it stops the stream.
pub struct StreamHandle {
    stop: Option<mpsc::Sender<()>>,
    pub info: String,
}

impl Drop for StreamHandle {
    fn drop(&mut self) {
        self.stop.take();
    }
}

/// Captured audio, resampled to 48 kHz with `channels` channels (i16 interleaved).
pub type Ring = Arc<Mutex<VecDeque<i16>>>;

fn spawn_stream(
    build: impl FnOnce() -> Result<(cpal::Stream, String), String> + Send + 'static,
    on_error: Arc<dyn Fn(String) + Send + Sync>,
) -> Result<StreamHandle, String> {
    let (tx, rx) = mpsc::channel::<()>();
    let (ready_tx, ready_rx) = mpsc::channel::<Result<String, String>>();
    std::thread::Builder::new().name("decibel-audio".into()).spawn(move || {
        match build() {
            Ok((stream, info)) => {
                if let Err(e) = stream.play() {
                    let _ = ready_tx.send(Err(e.to_string()));
                    return;
                }
                let _ = ready_tx.send(Ok(info));
                let _ = rx.recv(); // until the handle is dropped
                drop(stream);
            }
            Err(e) => {
                on_error(e.clone());
                let _ = ready_tx.send(Err(e));
            }
        }
    }).map_err(|e| e.to_string())?;
    // A device held by another program (e.g. raw hardware under PipeWire) can block forever: give up after 3 s.
    let info = match ready_rx.recv_timeout(std::time::Duration::from_secs(3)) {
        Ok(r) => r?,
        Err(_) => return Err("the audio device didn't answer (it may be in use by another program)".into()),
    };
    Ok(StreamHandle { stop: Some(tx), info })
}

/// Open the microphone; samples arrive in `ring` as 48 kHz i16 with `channels` channels.
pub fn open_input(id: &str, channels: usize, ring: Ring, on_error: Arc<dyn Fn(String) + Send + Sync>) -> Result<StreamHandle, String> {
    let mut last = String::from("no microphone found");
    for cand in candidates(id) {
        let before = ring.lock().len();
        match open_input_one(&cand, channels, ring.clone(), on_error.clone()) {
            Ok(h) => {
                let t = std::time::Instant::now();
                while ring.lock().len() <= before && t.elapsed() < std::time::Duration::from_millis(600) {
                    std::thread::sleep(std::time::Duration::from_millis(20));
                }
                if ring.lock().len() > before {
                    return Ok(h);
                }
                log::warn!("input {cand:?} opened but records nothing; trying the next one");
                last = format!("{} records nothing", if cand.is_empty() { "default" } else { &cand });
            }
            Err(e) => last = e,
        }
    }
    Err(last)
}

fn open_input_one(id: &str, channels: usize, ring: Ring, on_error: Arc<dyn Fn(String) + Send + Sync>) -> Result<StreamHandle, String> {
    let id = id.to_string();
    let err2 = on_error.clone();
    spawn_stream(move || {
        let d = find(true, &id).ok_or("no microphone found")?;
        let cfg = pick_config(&d, true).ok_or("the microphone has no usable format")?;
        let dev_ch = cfg.channels() as usize;
        let rate = cfg.sample_rate().0;
        let info = format!("{} {} Hz {}ch {:?}", d.name().unwrap_or_default(), rate, dev_ch, cfg.sample_format());
        let mut rs = Resampler::new(rate, RATE, channels);
        let mut tmp = Vec::<f32>::new();
        let mut res = Vec::<f32>::new();
        let mut handle = move |data: &[f32]| {
            tmp.clear();
            res.clear();
            remap(data, dev_ch, channels, &mut tmp);
            rs.process(&tmp, &mut res);
            let mut q = ring.lock();
            q.extend(res.iter().map(|&v| crate::dsp::f32_to_i16(v)));
            let cap = RATE as usize * channels / 2; // keep at most 500 ms
            while q.len() > cap {
                q.pop_front();
            }
        };
        let e = err2.clone();
        let errf = move |x: cpal::StreamError| e(x.to_string());
        let sc: cpal::StreamConfig = cfg.clone().into();
        let stream = match cfg.sample_format() {
            cpal::SampleFormat::I16 => {
                let mut f = Vec::<f32>::new();
                d.build_input_stream(&sc, move |data: &[i16], _| {
                    f.clear();
                    f.extend(data.iter().map(|&v| v as f32 / 32768.0));
                    handle(&f)
                }, errf, None)
            }
            _ => d.build_input_stream(&sc, move |data: &[f32], _| handle(data), errf, None),
        }.map_err(|e| e.to_string())?;
        Ok((stream, info))
    }, on_error)
}

/// Open the speakers; they play from `ring` (48 kHz stereo i16), silence when it runs dry.
/// Tries the chosen device, then fallbacks, and keeps the first one that really pulls audio.
pub fn open_output(id: &str, ring: Ring, on_error: Arc<dyn Fn(String) + Send + Sync>) -> Result<StreamHandle, String> {
    let mut last = String::from("no speaker or headphones found");
    for cand in candidates(id) {
        let pulls = Arc::new(std::sync::atomic::AtomicUsize::new(0));
        match open_output_one(&cand, ring.clone(), on_error.clone(), pulls.clone()) {
            Ok(h) => {
                let t = std::time::Instant::now();
                while pulls.load(std::sync::atomic::Ordering::Relaxed) == 0 && t.elapsed() < std::time::Duration::from_millis(600) {
                    std::thread::sleep(std::time::Duration::from_millis(20));
                }
                if pulls.load(std::sync::atomic::Ordering::Relaxed) > 0 {
                    return Ok(h);
                }
                log::warn!("output {cand:?} opened but plays nothing; trying the next one");
                last = format!("{} does not play audio", if cand.is_empty() { "default" } else { &cand });
            }
            Err(e) => last = e,
        }
    }
    Err(last)
}

fn open_output_one(id: &str, ring: Ring, on_error: Arc<dyn Fn(String) + Send + Sync>, pulls: Arc<std::sync::atomic::AtomicUsize>) -> Result<StreamHandle, String> {
    let id = id.to_string();
    let err2 = on_error.clone();
    spawn_stream(move || {
        let d = find(false, &id).ok_or("no speaker or headphones found")?;
        let cfg = pick_config(&d, false).ok_or("the speaker has no usable format")?;
        let dev_ch = cfg.channels() as usize;
        let rate = cfg.sample_rate().0;
        let info = format!("{} {} Hz {}ch {:?}", d.name().unwrap_or_default(), rate, dev_ch, cfg.sample_format());
        let mut rs = Resampler::new(RATE, rate, 2);
        let mut pending: VecDeque<f32> = VecDeque::new(); // device-rate stereo
        let mut chunk = Vec::<f32>::new();
        let mut res = Vec::<f32>::new();
        let mut mapped = Vec::<f32>::new();
        let mut fill = move |out_len: usize| -> Vec<f32> {
            pulls.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
            let need_stereo = out_len / dev_ch * 2;
            while pending.len() < need_stereo {
                chunk.clear();
                {
                    let mut q = ring.lock();
                    if q.is_empty() {
                        break;
                    }
                    let n = q.len().min(960);
                    chunk.extend(q.drain(..n).map(|v| v as f32 / 32768.0));
                }
                res.clear();
                rs.process(&chunk, &mut res);
                pending.extend(res.iter());
            }
            let mut st: Vec<f32> = pending.drain(..need_stereo.min(pending.len())).collect();
            st.resize(need_stereo, 0.0);
            mapped.clear();
            remap(&st, 2, dev_ch, &mut mapped);
            mapped.clone()
        };
        let e = err2.clone();
        let errf = move |x: cpal::StreamError| e(x.to_string());
        let sc: cpal::StreamConfig = cfg.clone().into();
        let stream = match cfg.sample_format() {
            cpal::SampleFormat::I16 => d.build_output_stream(&sc, move |data: &mut [i16], _| {
                let v = fill(data.len());
                for (o, s) in data.iter_mut().zip(v) { *o = crate::dsp::f32_to_i16(s) }
            }, errf, None),
            _ => d.build_output_stream(&sc, move |data: &mut [f32], _| {
                let v = fill(data.len());
                data.copy_from_slice(&v[..data.len()]);
            }, errf, None),
        }.map_err(|e| e.to_string())?;
        Ok((stream, info))
    }, on_error)
}
