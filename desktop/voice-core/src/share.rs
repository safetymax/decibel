//! Screen share sending for the desktop app (M2b §6): capture a screen or window natively
//! (libwebrtc DesktopCapturer; Linux/Wayland = the system's portal picker), turn BGRA frames into
//! NV12 at the chosen quality, feed a screencast video track and answer the relay's upload offer.
//! The webview never touches the pixels. A test pattern source lets tests run without a screen.

use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::Arc;
use std::time::{Duration, Instant};

use libwebrtc::desktop_capturer::{CaptureError, DesktopCaptureSourceType, DesktopCapturer, DesktopCapturerOptions};
use libwebrtc::native::yuv_helper;
use libwebrtc::peer_connection::PeerConnection;
use libwebrtc::peer_connection_factory::native::PeerConnectionFactoryExt;
use libwebrtc::prelude::*;
use libwebrtc::video_frame::NV12Buffer;
use libwebrtc::video_source::native::NativeVideoSource;
use parking_lot::Mutex;

use crate::appaudio::AppCapture;
use crate::dsp::{FRAME, RATE};
use crate::screen::fit;
use libwebrtc::audio_frame::AudioFrame;
use libwebrtc::audio_source::native::NativeAudioSource;
use libwebrtc::audio_source::AudioSourceOptions;
use std::borrow::Cow;
use crate::{factory, runtime};

/// What to share.
#[derive(Clone, Debug, PartialEq, serde::Deserialize, serde::Serialize)]
#[serde(tag = "kind", rename_all = "snake_case")]
pub enum ShareSource {
    Screen { id: u64 },
    Window { id: u64 },
    /// Linux: the system's own picker (xdg-desktop-portal), which also asks for permission.
    Portal,
    /// Moving bars, for tests and the debug panel.
    TestPattern,
}

/// One entry of the picker.
#[derive(Clone, Debug, serde::Serialize)]
pub struct SourceInfo {
    pub source: ShareSource,
    pub title: String,
    /// JPEG with the 4-byte size header (like screen viewing), empty when none could be taken.
    pub thumb: Vec<u8>,
}

/// The size and frame rate to send.
#[derive(Clone, Copy, Debug, serde::Deserialize)]
pub struct ShareQuality {
    pub width: u32,
    pub height: u32,
    pub fps: u32,
    pub kbps: u32,
}

/// Whether this OS lists sources itself (Windows, X11) or needs the portal picker (Wayland).
pub fn needs_portal() -> bool {
    cfg!(target_os = "linux") && std::env::var_os("WAYLAND_DISPLAY").is_some()
}

/// Screens and windows to pick from, with small thumbnails (max 320 x 180). Slow-ish (one capture
/// per source): call it off the UI thread. Empty under Wayland (use ShareSource::Portal).
pub fn sources(with_thumbs: bool) -> Vec<SourceInfo> {
    if needs_portal() {
        return vec![];
    }
    let mut out = vec![];
    for (ty, window) in [(DesktopCaptureSourceType::Screen, false), (DesktopCaptureSourceType::Window, true)] {
        let Some(cap) = DesktopCapturer::new(DesktopCapturerOptions::new(ty)) else { continue };
        for (n, s) in cap.get_source_list().into_iter().enumerate().take(40) {
            let title = s.title();
            if window && title.trim().is_empty() {
                continue;
            }
            let source = if window { ShareSource::Window { id: s.id() } } else { ShareSource::Screen { id: s.id() } };
            let title = if window { title } else if title.trim().is_empty() { format!("Screen {}", n + 1) } else { title };
            let thumb = if with_thumbs { thumbnail(&source).unwrap_or_default() } else { vec![] };
            out.push(SourceInfo { source, title, thumb });
        }
    }
    out
}

/// One frame of a source, scaled to fit 320 x 180, as JPEG with the size header.
pub fn thumbnail(source: &ShareSource) -> Option<Vec<u8>> {
    let got: Arc<Mutex<Option<Vec<u8>>>> = Default::default();
    let g = got.clone();
    let mut cap = open(source)?;
    let deadline = Instant::now() + Duration::from_millis(600);
    let (ty_id, _) = source_id(source)?;
    let pick = cap.get_source_list().into_iter().find(|s| s.id() == ty_id);
    cap.start_capture(pick, move |r| {
        if let Ok(f) = r {
            let (w, h) = ((f.width() as u32) & !1, (f.height() as u32) & !1);
            if w >= 2 && h >= 2 {
                if let Some(nv) = to_nv12(f.data(), f.stride(), w, h, 320, 180) {
                    *g.lock() = jpeg_nv12(&nv);
                }
            }
        }
    });
    while Instant::now() < deadline && got.lock().is_none() {
        cap.capture_frame();
        std::thread::sleep(Duration::from_millis(30));
    }
    let r = got.lock().take();
    r
}

fn source_id(s: &ShareSource) -> Option<(u64, DesktopCaptureSourceType)> {
    match s {
        ShareSource::Screen { id } => Some((*id, DesktopCaptureSourceType::Screen)),
        ShareSource::Window { id } => Some((*id, DesktopCaptureSourceType::Window)),
        _ => None,
    }
}

fn open(s: &ShareSource) -> Option<DesktopCapturer> {
    let ty = match s {
        ShareSource::Screen { .. } => DesktopCaptureSourceType::Screen,
        ShareSource::Window { .. } => DesktopCaptureSourceType::Window,
        #[cfg(target_os = "linux")]
        ShareSource::Portal => DesktopCaptureSourceType::Generic,
        #[cfg(not(target_os = "linux"))]
        ShareSource::Portal => DesktopCaptureSourceType::Screen,
        ShareSource::TestPattern => return None,
    };
    let mut o = DesktopCapturerOptions::new(ty);
    o.set_include_cursor(true);
    DesktopCapturer::new(o)
}

/// BGRA (libyuv "ARGB") -> NV12, scaled to fit (mw, mh). w and h must be even.
pub fn to_nv12(bgra: &[u8], stride: u32, w: u32, h: u32, mw: u32, mh: u32) -> Option<NV12Buffer> {
    if w < 2 || h < 2 || (stride as usize) * (h as usize) > bgra.len() {
        return None;
    }
    let mut nv = NV12Buffer::new(w, h);
    let (sy, suv) = nv.strides();
    let (y, uv) = nv.data_mut();
    yuv_helper::argb_to_nv12(bgra, stride, y, sy, uv, suv, w as i32, h as i32);
    let (tw, th) = fit(w, h, mw, mh);
    Some(if (tw, th) != (w, h) { nv.scale(tw as i32, th as i32) } else { nv })
}

fn jpeg_nv12(nv: &NV12Buffer) -> Option<Vec<u8>> {
    let (w, h) = (nv.width(), nv.height());
    let (sy, suv) = nv.strides();
    let (y, uv) = nv.data();
    let mut rgba = vec![0u8; (w * h * 4) as usize];
    yuv_helper::nv12_to_abgr(y, sy, uv, suv, &mut rgba, w * 4, w as i32, h as i32);
    let mut out = Vec::with_capacity(4 + (w * h / 8) as usize);
    out.extend_from_slice(&(w as u16).to_le_bytes());
    out.extend_from_slice(&(h as u16).to_le_bytes());
    jpeg_encoder::Encoder::new(&mut out, 80).encode(&rgba, w as u16, h as u16, jpeg_encoder::ColorType::Rgba).ok()?;
    Some(out)
}

/// Sender numbers (debug panel, the sharer's own info line).
#[derive(Clone, Debug, Default, serde::Serialize)]
pub struct ShareStats {
    pub width: u32,
    pub height: u32,
    /// Frames captured and handed to the encoder per second.
    pub fps: u32,
    pub frames: u64,
}

/// Told once when sharing ends by itself (the window closed, the portal said no), with the reason.
pub type OnEnded = Arc<dyn Fn(String) + Send + Sync>;

struct Inner {
    stop: AtomicBool,
    frames: AtomicU64,
    stats: Mutex<(ShareStats, Instant, u64)>,
    pc: Mutex<Option<PeerConnection>>,
    preview: Mutex<Option<(u32, u32, Arc<dyn Fn(Vec<u8>) + Send + Sync>, Arc<AtomicBool>)>>,
    /// The shared app's sound (Linux), while sharing with sound.
    sound: Mutex<Option<AppCapture>>,
}

/// One running share: the capture thread and the upload connection.
#[derive(Clone)]
pub struct ScreenShare {
    inner: Arc<Inner>,
}

impl ScreenShare {
    /// Start capturing `source` and answer the relay's upload `offer`. Returns the answer SDP.
    /// `sound_app` (Linux): also send that app's sound (the offer must have the audio slot).
    pub async fn start(source: ShareSource, q: ShareQuality, offer: String, sound_app: Option<String>, on_ended: OnEnded) -> Result<(Self, String), String> {
        runtime().spawn(async move { start(source, q, offer, sound_app, on_ended).await }).await.map_err(|e| e.to_string())?
    }

    pub fn stats(&self) -> ShareStats {
        self.inner.stats.lock().0.clone()
    }

    /// Show my own share to me (small, from the capture side): frames like screen viewing.
    pub fn preview(&self, max_w: u32, max_h: u32, sink: Arc<dyn Fn(Vec<u8>) + Send + Sync>) {
        *self.inner.preview.lock() = Some((max_w.clamp(160, 1920), max_h.clamp(90, 1080), sink, Arc::new(AtomicBool::new(false))));
    }
    pub fn preview_ack(&self) {
        if let Some(p) = self.inner.preview.lock().as_ref() {
            p.3.store(false, Ordering::Release);
        }
    }
    pub fn unpreview(&self) {
        *self.inner.preview.lock() = None;
    }

    pub fn stop(&self) {
        self.inner.stop.store(true, Ordering::Release);
        self.inner.sound.lock().take();
        if let Some(pc) = self.inner.pc.lock().take() {
            pc.close();
        }
    }
}

impl Drop for Inner {
    fn drop(&mut self) {
        self.stop.store(true, Ordering::Release);
        if let Some(pc) = self.pc.lock().take() {
            pc.close();
        }
    }
}

async fn start(source: ShareSource, q: ShareQuality, offer: String, sound_app: Option<String>, on_ended: OnEnded) -> Result<(ScreenShare, String), String> {
    let q = ShareQuality { width: q.width.clamp(320, 3840), height: q.height.clamp(180, 2160), fps: q.fps.clamp(1, 60), kbps: q.kbps.clamp(200, 20000) };
    let video = NativeVideoSource::new(VideoResolution { width: q.width, height: q.height }, true);
    let inner = Arc::new(Inner { stop: AtomicBool::new(false), frames: AtomicU64::new(0), stats: Mutex::new((ShareStats::default(), Instant::now(), 0)), pc: Mutex::new(None), preview: Mutex::new(None), sound: Mutex::new(None) });

    // Capture first: if the source can't be opened (or the portal is refused) we answer nothing.
    let (ready_tx, ready_rx) = tokio::sync::oneshot::channel::<Result<(), String>>();
    {
        let (inner, video, on_ended, source) = (inner.clone(), video.clone(), on_ended.clone(), source.clone());
        std::thread::Builder::new()
            .name("decibel-share".into())
            .spawn(move || capture_loop(source, q, inner, video, on_ended, ready_tx))
            .map_err(|e| e.to_string())?;
    }
    match tokio::time::timeout(Duration::from_secs(120), ready_rx).await {
        Ok(Ok(Ok(()))) => {}
        Ok(Ok(Err(e))) => return Err(e),
        _ => {
            inner.stop.store(true, Ordering::Release);
            return Err("The screen capture didn't start.".into());
        }
    }

    let offer = SessionDescription::parse(&offer, SdpType::Offer).map_err(|e| format!("bad offer: {e:?}"))?;
    let mut cfg = RtcConfiguration::default();
    cfg.continual_gathering_policy = ContinualGatheringPolicy::GatherOnce;
    let pc = factory().create_peer_connection(cfg).map_err(|e| e.message)?;
    {
        let (me, ended) = (Arc::downgrade(&inner), on_ended.clone());
        pc.on_connection_state_change(Some(Box::new(move |s| {
            if s == PeerConnectionState::Failed {
                if let Some(i) = me.upgrade() {
                    if !i.stop.swap(true, Ordering::AcqRel) {
                        ended("The connection for your stream failed.".into());
                    }
                }
            }
        })));
    }
    pc.set_remote_description(offer).await.map_err(|e| e.message)?;
    let track = factory().create_video_track("screen", video);
    let sender = pc.add_track(MediaStreamTrack::Video(track), &["screen"]).map_err(|e| e.message)?;
    if let Some(app) = sound_app.filter(|a| !a.is_empty()) {
        let src = NativeAudioSource::new(AudioSourceOptions { echo_cancellation: false, noise_suppression: false, auto_gain_control: false }, RATE, 2, 100);
        let at = factory().create_audio_track("screen-sound", src.clone());
        pc.add_track(MediaStreamTrack::Audio(at), &["screen"]).map_err(|e| e.message)?;
        let cap = AppCapture::start(app, Arc::new(move |f: &[i16]| {
            let fr = AudioFrame { data: Cow::Owned(f.to_vec()), sample_rate: RATE, num_channels: 2, samples_per_channel: FRAME as u32 };
            let _ = runtime().block_on(src.capture_frame(&fr));
        }))?;
        *inner.sound.lock() = Some(cap);
    }
    let ans = pc.create_answer(AnswerOptions::default()).await.map_err(|e| e.message)?;
    pc.set_local_description(ans).await.map_err(|e| e.message)?;
    let mut p = sender.parameters();
    for e in p.encodings.iter_mut() {
        e.max_bitrate = Some(q.kbps as u64 * 1000);
        e.max_framerate = Some(q.fps as f64);
    }
    let _ = sender.set_parameters(p);
    let deadline = Instant::now() + Duration::from_secs(3);
    while pc.ice_gathering_state() != IceGatheringState::Complete && Instant::now() < deadline {
        tokio::time::sleep(Duration::from_millis(20)).await;
    }
    let sdp = pc.current_local_description().map(|d| d.to_string()).ok_or("no answer")?;
    *inner.pc.lock() = Some(pc);
    Ok((ScreenShare { inner }, sdp))
}

fn capture_loop(source: ShareSource, q: ShareQuality, inner: Arc<Inner>, video: NativeVideoSource, on_ended: OnEnded, ready: tokio::sync::oneshot::Sender<Result<(), String>>) {
    let period = Duration::from_micros(1_000_000 / q.fps as u64);
    let t0 = Instant::now();
    let push = {
        let inner = inner.clone();
        move |mut nv: NV12Buffer| {
            let n = inner.frames.fetch_add(1, Ordering::Relaxed) + 1;
            {
                let mut st = inner.stats.lock();
                st.0.width = nv.width();
                st.0.height = nv.height();
                st.0.frames = n;
                let el = st.1.elapsed();
                if el >= Duration::from_secs(1) {
                    st.0.fps = ((n - st.2) as f64 / el.as_secs_f64()).round() as u32;
                    st.1 = Instant::now();
                    st.2 = n;
                }
            }
            let prev = inner.preview.lock().as_ref().map(|p| (p.0, p.1, p.2.clone(), p.3.clone()));
            if let Some((mw, mh, sink, busy)) = prev {
                if !busy.swap(true, Ordering::AcqRel) {
                    let (tw, th) = fit(nv.width(), nv.height(), mw, mh);
                    let j = if (tw, th) != (nv.width(), nv.height()) { jpeg_nv12(&nv.scale(tw as i32, th as i32)) } else { jpeg_nv12(&nv) };
                    match j {
                        Some(j) => sink(j),
                        None => busy.store(false, Ordering::Release),
                    }
                }
            }
            let frame = VideoFrame { rotation: VideoRotation::VideoRotation0, timestamp_us: t0.elapsed().as_micros() as i64, frame_metadata: None, buffer: nv };
            video.capture_frame(&frame);
        }
    };

    if source == ShareSource::TestPattern {
        let _ = ready.send(Ok(()));
        let (w, h) = (q.width & !1, q.height & !1);
        let mut bgra = vec![0u8; (w * h * 4) as usize];
        let mut tick = 0u32;
        while !inner.stop.load(Ordering::Acquire) {
            let started = Instant::now();
            test_pattern(&mut bgra, w, h, tick);
            tick = tick.wrapping_add(1);
            if let Some(nv) = to_nv12(&bgra, w * 4, w, h, q.width, q.height) {
                push(nv);
            }
            std::thread::sleep(period.saturating_sub(started.elapsed()));
        }
        return;
    }

    let Some(mut cap) = open(&source) else {
        let _ = ready.send(Err("Decibel can't capture this screen or window on this computer.".into()));
        return;
    };
    let pick = source_id(&source).and_then(|(id, _)| cap.get_source_list().into_iter().find(|s| s.id() == id));
    if source_id(&source).is_some() && pick.is_none() {
        let _ = ready.send(Err("That window or screen is gone.".into()));
        return;
    }
    // State shared with the capture callback: first frame -> ready; permanent error -> ended.
    let first: Arc<Mutex<Option<tokio::sync::oneshot::Sender<Result<(), String>>>>> = Arc::new(Mutex::new(Some(ready)));
    let failed = Arc::new(AtomicBool::new(false));
    let latest: Arc<Mutex<Option<NV12Buffer>>> = Default::default();
    {
        let (first, failed, latest) = (first.clone(), failed.clone(), latest.clone());
        cap.start_capture(pick, move |r| match r {
            Ok(f) => {
                let (w, h) = ((f.width() as u32) & !1, (f.height() as u32) & !1);
                if let Some(nv) = to_nv12(f.data(), f.stride(), w, h, q.width, q.height) {
                    *latest.lock() = Some(nv);
                    if let Some(tx) = first.lock().take() {
                        let _ = tx.send(Ok(()));
                    }
                }
            }
            Err(CaptureError::Permanent) => failed.store(true, Ordering::Release),
            Err(CaptureError::Temporary) => {}
        });
    }
    while !inner.stop.load(Ordering::Acquire) {
        let started = Instant::now();
        cap.capture_frame();
        if let Some(nv) = latest.lock().take() {
            push(nv);
        }
        if failed.load(Ordering::Acquire) {
            if let Some(tx) = first.lock().take() {
                let _ = tx.send(Err(if source == ShareSource::Portal { "Sharing was cancelled or isn't allowed.".into() } else { "The screen capture stopped.".into() }));
                return;
            }
            if !inner.stop.swap(true, Ordering::AcqRel) {
                on_ended("The shared window or screen went away.".into());
            }
            break;
        }
        std::thread::sleep(period.saturating_sub(started.elapsed()));
    }
}

/// Moving diagonal bars, calm colors (no flashing): something visibly alive for tests.
fn test_pattern(bgra: &mut [u8], w: u32, h: u32, tick: u32) {
    for y in 0..h {
        for x in 0..w {
            let i = ((y * w + x) * 4) as usize;
            let band = ((x + y + tick * 4) / 64) % 4;
            let (r, g, b) = [(0xff, 0x8f, 0x7e), (0xf3, 0xd6, 0x7a), (0x9d, 0xb7, 0xd5), (0x15, 0x13, 0x1c)][band as usize];
            bgra[i] = b;
            bgra[i + 1] = g;
            bgra[i + 2] = r;
            bgra[i + 3] = 255;
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn converts_and_scales_bgra() {
        let (w, h) = (640, 360);
        let mut bgra = vec![0u8; (w * h * 4) as usize];
        test_pattern(&mut bgra, w, h, 0);
        let nv = to_nv12(&bgra, w * 4, w, h, 320, 320).unwrap();
        assert_eq!((nv.width(), nv.height()), (320, 180));
        let j = jpeg_nv12(&nv).unwrap();
        assert_eq!(u16::from_le_bytes([j[0], j[1]]), 320);
        assert_eq!(&j[4..6], &[0xff, 0xd8]);
    }

    #[test]
    fn rejects_short_buffers() {
        assert!(to_nv12(&[0u8; 16], 8, 4, 4, 4, 4).is_none());
    }

    #[test]
    fn source_json_shape() {
        let s: ShareSource = serde_json::from_str(r#"{"kind":"window","id":42}"#).unwrap();
        assert_eq!(s, ShareSource::Window { id: 42 });
        let p: ShareSource = serde_json::from_str(r#"{"kind":"portal"}"#).unwrap();
        assert_eq!(p, ShareSource::Portal);
    }
}
