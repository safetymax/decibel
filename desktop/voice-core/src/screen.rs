//! Screen share viewing for the desktop app (M2b). The Linux webview has no WebRTC, so streams are
//! received here: one watch connection to the relay (the server offers, like voice), every remote
//! video track gets a reader, and frames of the streams someone looks at are scaled to the tile's
//! size, turned into JPEG and handed to the page (which draws them on a canvas). A viewer gets the
//! next frame only after it drew the last one, so a slow machine shows fewer frames, never lag.

use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::Arc;
use std::time::{Duration, Instant};

use futures_util::StreamExt;
use libwebrtc::native::yuv_helper;
use libwebrtc::peer_connection::PeerConnection;
use libwebrtc::prelude::*;
use libwebrtc::video_stream::native::NativeVideoStream;
use parking_lot::Mutex;

use crate::{factory, runtime};

/// Delivers one encoded frame to the page: 2 bytes width, 2 bytes height (little endian), JPEG.
pub type FrameSink = Arc<dyn Fn(Vec<u8>) + Send + Sync>;

/// Receive-side numbers for one stream (debug panel and the tile's info line).
#[derive(Clone, Debug, Default, serde::Serialize)]
pub struct StreamStats {
    pub width: u32,
    pub height: u32,
    pub fps: u32,
    /// Frames handed to the page per second (lower than fps on a busy machine).
    pub shown_fps: u32,
    pub frames: u64,
}

struct Viewer {
    max_w: u32,
    max_h: u32,
    sink: FrameSink,
    busy: Arc<AtomicBool>,
}

struct Reader {
    token: String,
    gen: u64,
    task: tokio::task::JoinHandle<()>,
}

/// Told when a stream starts (true) or ends (false) arriving.
pub type OnStream = Arc<dyn Fn(String, bool) + Send + Sync>;

/// Gets a share's sound: (sharer token, 10 ms-ish of interleaved stereo i16 at 48 kHz), or None when it ended.
pub type OnAudio = Arc<dyn Fn(&str, Option<&[i16]>) + Send + Sync>;

#[derive(Default)]
struct Counter {
    stats: StreamStats,
    window: (Option<Instant>, u32, u32),
}

struct Inner {
    on_stream: OnStream,
    pc: Mutex<Option<PeerConnection>>,
    readers: Mutex<HashMap<String, Reader>>,
    viewers: Mutex<HashMap<String, Viewer>>,
    counters: Mutex<HashMap<String, Counter>>,
    closed: AtomicBool,
    gen: AtomicU64,
    /// Sound of shares (kept apart from the video readers: same token, other track).
    audio_readers: Mutex<HashMap<String, Reader>>,
    on_audio: Mutex<Option<OnAudio>>,
}

/// The watch connection and its viewers.
#[derive(Clone)]
pub struct ScreenWatch {
    inner: Arc<Inner>,
}

impl ScreenWatch {
    pub fn new(on_stream: OnStream) -> Self {
        Self { inner: Arc::new(Inner { on_stream, pc: Default::default(), readers: Default::default(), viewers: Default::default(), counters: Default::default(), closed: AtomicBool::new(false), gen: AtomicU64::new(0), audio_readers: Default::default(), on_audio: Default::default() }) }
    }

    /// Where shares' sound goes (the voice engine's mixer). Without it, sound is ignored.
    pub fn set_on_audio(&self, f: OnAudio) {
        *self.inner.on_audio.lock() = Some(f);
    }

    /// Answer the relay's offer for the watch connection (created on the first call).
    pub async fn answer(&self, sdp: String) -> Result<String, String> {
        let i = self.inner.clone();
        runtime().spawn(async move { answer(i, sdp).await }).await.map_err(|e| e.to_string())?
    }

    /// Start sending frames of `token`'s stream, scaled to fit max_w x max_h.
    pub fn view(&self, token: &str, max_w: u32, max_h: u32, sink: FrameSink) {
        self.inner.viewers.lock().insert(token.into(), Viewer { max_w: max_w.clamp(160, 3840), max_h: max_h.clamp(90, 2160), sink, busy: Arc::new(AtomicBool::new(false)) });
    }

    /// The tile changed size.
    pub fn resize(&self, token: &str, max_w: u32, max_h: u32) {
        if let Some(v) = self.inner.viewers.lock().get_mut(token) {
            v.max_w = max_w.clamp(160, 3840);
            v.max_h = max_h.clamp(90, 2160);
        }
    }

    pub fn unview(&self, token: &str) {
        self.inner.viewers.lock().remove(token);
    }

    /// The page drew the last frame: the next one may come.
    pub fn ack(&self, token: &str) {
        if let Some(v) = self.inner.viewers.lock().get(token) {
            v.busy.store(false, Ordering::Release);
        }
    }

    pub fn stats(&self, token: &str) -> StreamStats {
        self.inner.counters.lock().get(token).map(|c| c.stats.clone()).unwrap_or_default()
    }

    /// Tokens whose streams currently arrive.
    pub fn streams(&self) -> Vec<String> {
        self.inner.readers.lock().values().map(|r| r.token.clone()).collect()
    }

    pub fn close(&self) {
        self.inner.closed.store(true, Ordering::Release);
        for (_, r) in self.inner.readers.lock().drain() {
            r.task.abort();
        }
        self.inner.viewers.lock().clear();
        let cb = self.inner.on_audio.lock().clone();
        for (_, r) in self.inner.audio_readers.lock().drain() {
            r.task.abort();
            if let Some(cb) = &cb {
                cb(&r.token, None);
            }
        }
        if let Some(pc) = self.inner.pc.lock().take() {
            pc.close();
        }
    }
}

impl Drop for Inner {
    fn drop(&mut self) {
        if let Some(pc) = self.pc.lock().take() {
            pc.close();
        }
    }
}

async fn answer(i: Arc<Inner>, sdp: String) -> Result<String, String> {
    let offer = SessionDescription::parse(&sdp, SdpType::Offer).map_err(|e| format!("bad offer: {e:?}"))?;
    let existing = i.pc.lock().clone();
    let pc = match existing {
        Some(pc) => {
            pc.set_remote_description(offer).await.map_err(|e| e.message)?;
            pc
        }
        None => {
            let mut cfg = RtcConfiguration::default();
            cfg.continual_gathering_policy = ContinualGatheringPolicy::GatherOnce;
            let pc = factory().create_peer_connection(cfg).map_err(|e| e.message)?;
            let me = Arc::downgrade(&i);
            pc.on_track(Some(Box::new(move |ev| {
                let Some(i) = me.upgrade() else { return };
                let t = match ev.track {
                    MediaStreamTrack::Video(t) => t,
                    MediaStreamTrack::Audio(a) => {
                        on_audio_track(&i, a, ev.streams.first().map(|s| s.id()), ev.transceiver.mid());
                        return;
                    }
                };
                let token = ev.streams.first().map(|s| s.id()).unwrap_or_else(|| t.id());
                // Like voice: the relay reuses transceivers, so key readers by mid and replace.
                let mid = ev.transceiver.mid().unwrap_or_else(|| t.id());
                let mut readers = i.readers.lock();
                let stale: Vec<String> = readers.iter().filter(|(k, r)| **k == mid || r.token == token).map(|(k, _)| k.clone()).collect();
                for k in stale {
                    if let Some(r) = readers.remove(&k) {
                        r.task.abort();
                    }
                }
                let gen = i.gen.fetch_add(1, Ordering::Relaxed);
                let (i2, tok2, mid2) = (i.clone(), token.clone(), mid.clone());
                let task = runtime().spawn(async move {
                    let mut st = NativeVideoStream::new(t);
                    while let Some(f) = st.next().await {
                        if i2.closed.load(Ordering::Acquire) {
                            return;
                        }
                        on_frame(&i2, &tok2, f);
                    }
                    // The track ended: only report it if this reader is still the current one.
                    let current = {
                        let mut rs = i2.readers.lock();
                        let cur = rs.get(&mid2).is_some_and(|r| r.gen == gen);
                        if cur {
                            rs.remove(&mid2);
                        }
                        cur
                    };
                    if current {
                        (i2.on_stream)(tok2, false);
                    }
                });
                readers.insert(mid, Reader { token: token.clone(), gen, task });
                drop(readers);
                (i.on_stream)(token, true);
            })));
            pc.set_remote_description(offer).await.map_err(|e| e.message)?;
            *i.pc.lock() = Some(pc.clone());
            pc
        }
    };
    let ans = pc.create_answer(AnswerOptions::default()).await.map_err(|e| e.message)?;
    pc.set_local_description(ans).await.map_err(|e| e.message)?;
    let deadline = Instant::now() + Duration::from_secs(3);
    while pc.ice_gathering_state() != IceGatheringState::Complete && Instant::now() < deadline {
        tokio::time::sleep(Duration::from_millis(20)).await;
    }
    pc.current_local_description().map(|d| d.to_string()).ok_or_else(|| "no local description".into())
}

/// A share's sound arrived: decode it and hand it to on_audio (replaces an older reader of the same slot or sharer).
fn on_audio_track(i: &Arc<Inner>, a: libwebrtc::audio_track::RtcAudioTrack, stream: Option<String>, mid: Option<String>) {
    let token = stream.unwrap_or_else(|| a.id());
    let mid = mid.unwrap_or_else(|| a.id());
    let mut readers = i.audio_readers.lock();
    let stale: Vec<String> = readers.iter().filter(|(k, r)| **k == mid || r.token == token).map(|(k, _)| k.clone()).collect();
    for k in stale {
        if let Some(r) = readers.remove(&k) {
            r.task.abort();
        }
    }
    let gen = i.gen.fetch_add(1, Ordering::Relaxed);
    let (i2, tok2, mid2) = (i.clone(), token.clone(), mid.clone());
    let task = runtime().spawn(async move {
        let mut st = libwebrtc::audio_stream::native::NativeAudioStream::new(a, crate::dsp::RATE as i32, 2);
        while let Some(f) = st.next().await {
            if i2.closed.load(Ordering::Acquire) {
                return;
            }
            let cb = i2.on_audio.lock().clone();
            if let Some(cb) = cb {
                cb(&tok2, Some(&f.data));
            }
        }
        let current = {
            let mut rs = i2.audio_readers.lock();
            let cur = rs.get(&mid2).is_some_and(|r| r.gen == gen);
            if cur {
                rs.remove(&mid2);
            }
            cur
        };
        if current {
            if let Some(cb) = i2.on_audio.lock().clone() {
                cb(&tok2, None);
            }
        }
    });
    readers.insert(mid, Reader { token, gen, task });
}

fn on_frame(i: &Arc<Inner>, token: &str, f: libwebrtc::video_frame::BoxVideoFrame) {
    let (w, h) = (f.buffer.width(), f.buffer.height());
    let send = {
        let viewers = i.viewers.lock();
        viewers.get(token).and_then(|v| {
            // Busy = the page hasn't drawn the last frame yet: skip this one.
            if v.busy.swap(true, Ordering::AcqRel) {
                return None;
            }
            Some((v.max_w, v.max_h, v.sink.clone(), v.busy.clone()))
        })
    };
    count(i, token, w, h, send.is_some());
    let Some((mw, mh, sink, busy)) = send else { return };
    let i420 = f.buffer.to_i420();
    // Encoding takes a few ms: off the receive task, on the blocking pool.
    runtime().spawn_blocking(move || match encode(i420, mw, mh) {
        Some(bytes) => sink(bytes),
        None => busy.store(false, Ordering::Release),
    });
}

fn count(i: &Arc<Inner>, token: &str, w: u32, h: u32, shown: bool) {
    let mut cs = i.counters.lock();
    let c = cs.entry(token.into()).or_default();
    c.stats.width = w;
    c.stats.height = h;
    c.stats.frames += 1;
    let now = Instant::now();
    let start = *c.window.0.get_or_insert(now);
    c.window.1 += 1;
    c.window.2 += shown as u32;
    let el = now.duration_since(start);
    if el >= Duration::from_secs(1) {
        let s = el.as_secs_f32();
        c.stats.fps = (c.window.1 as f32 / s).round() as u32;
        c.stats.shown_fps = (c.window.2 as f32 / s).round() as u32;
        c.window = (Some(now), 0, 0);
    }
}

/// Fit (w, h) into (mw, mh) keeping the aspect ratio, never upscaling; even sizes for I420.
pub fn fit(w: u32, h: u32, mw: u32, mh: u32) -> (u32, u32) {
    if w == 0 || h == 0 {
        return (0, 0);
    }
    let k = (mw as f64 / w as f64).min(mh as f64 / h as f64).min(1.0);
    let even = |x: f64| ((x.round() as u32) & !1).max(2);
    (even(w as f64 * k), even(h as f64 * k))
}

/// I420 frame -> scaled RGBA -> JPEG with the 4-byte size header.
fn encode(mut i420: libwebrtc::video_frame::I420Buffer, mw: u32, mh: u32) -> Option<Vec<u8>> {
    let (w, h) = (i420.width(), i420.height());
    let (tw, th) = fit(w, h, mw, mh);
    if tw == 0 {
        return None;
    }
    let img = if (tw, th) != (w, h) { i420.scale(tw as i32, th as i32) } else { i420 };
    let (sy, su, sv) = img.strides();
    let (y, u, v) = img.data();
    let mut rgba = vec![0u8; (tw * th * 4) as usize];
    yuv_helper::i420_to_abgr(y, sy, u, su, v, sv, &mut rgba, tw * 4, tw as i32, th as i32);
    let mut out = Vec::with_capacity(4 + (tw * th / 8) as usize);
    out.extend_from_slice(&(tw as u16).to_le_bytes());
    out.extend_from_slice(&(th as u16).to_le_bytes());
    let enc = jpeg_encoder::Encoder::new(&mut out, 86);
    enc.encode(&rgba, tw as u16, th as u16, jpeg_encoder::ColorType::Rgba).ok()?;
    Some(out)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn fit_keeps_aspect_and_never_upscales() {
        assert_eq!(fit(1920, 1080, 960, 1000), (960, 540));
        assert_eq!(fit(1920, 1080, 4000, 4000), (1920, 1080));
        assert_eq!(fit(1280, 720, 300, 300), (300, 168));
        assert_eq!(fit(0, 720, 300, 300), (0, 0));
    }

    /// A local sender with a synthetic screen track -> ScreenWatch -> a viewer gets JPEG frames
    /// scaled to its size, and the stream is announced under the sender's stream id (the token).
    #[test]
    fn receives_and_encodes_a_stream() {
        use libwebrtc::video_frame::{I420Buffer, VideoFrame, VideoRotation};
        use libwebrtc::video_source::native::NativeVideoSource;
        use libwebrtc::video_source::VideoResolution;
        use libwebrtc::peer_connection_factory::native::PeerConnectionFactoryExt;
        let announced = Arc::new(Mutex::new(Vec::<(String, bool)>::new()));
        let a2 = announced.clone();
        let watch = ScreenWatch::new(Arc::new(move |t, on| a2.lock().push((t, on))));
        let frames = Arc::new(Mutex::new(Vec::<(u16, u16)>::new()));
        let rt = runtime();
        let (sender, src) = rt.block_on(async {
            let pc = factory().create_peer_connection(RtcConfiguration::default()).unwrap();
            let src = NativeVideoSource::new(VideoResolution { width: 1280, height: 720 }, true);
            let track = factory().create_video_track("screen", src.clone());
            pc.add_track(MediaStreamTrack::Video(track), &["alice"]).unwrap();
            let offer = pc.create_offer(OfferOptions::default()).await.unwrap();
            // No candidates in it (the crate can't read a pending offer back): the answer's are
            // enough, the watcher learns the sender's address from its connectivity checks.
            let sdp = offer.to_string();
            pc.set_local_description(offer).await.unwrap();
            let ans = watch.answer(sdp).await.unwrap();
            pc.set_remote_description(SessionDescription::parse(&ans, SdpType::Answer).unwrap()).await.unwrap();
            (pc, src)
        });
        let f2 = frames.clone();
        let w2 = watch.clone();
        watch.view("alice", 640, 640, Arc::new(move |b: Vec<u8>| {
            f2.lock().push((u16::from_le_bytes([b[0], b[1]]), u16::from_le_bytes([b[2], b[3]])));
            w2.ack("alice");
        }));
        let start = Instant::now();
        let mut n = 0i64;
        while frames.lock().len() < 5 && start.elapsed() < Duration::from_secs(15) {
            let mut buf = I420Buffer::new(1280, 720);
            let (y, _, _) = buf.data_mut();
            for (k, px) in y.iter_mut().enumerate() { *px = ((k as i64 + n * 7) % 255) as u8; }
            let mut f = VideoFrame::new(VideoRotation::VideoRotation0, buf);
            f.timestamp_us = n * 33_000;
            src.capture_frame(&f);
            n += 1;
            std::thread::sleep(Duration::from_millis(33));
        }
        let got = frames.lock().clone();
        assert!(got.len() >= 5, "only {} frames arrived", got.len());
        assert!(got.iter().all(|&(w, h)| w <= 640 && h <= 640 && w > 0), "{got:?}");
        assert!(announced.lock().contains(&("alice".to_string(), true)), "{:?}", announced.lock());
        assert!(watch.stats("alice").frames >= 5);
        watch.close();
        sender.close();
    }

    #[test]
    fn encodes_a_jpeg_with_the_size_header() {
        let buf = libwebrtc::video_frame::I420Buffer::new(640, 360);
        let out = encode(buf, 320, 320).expect("encoded");
        assert_eq!(u16::from_le_bytes([out[0], out[1]]), 320);
        assert_eq!(u16::from_le_bytes([out[2], out[3]]), 180);
        assert_eq!(&out[4..6], &[0xFF, 0xD8]); // JPEG start marker
    }
}
