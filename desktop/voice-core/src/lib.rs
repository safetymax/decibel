//! Native voice for the Decibel desktop app: Google's libwebrtc (via LiveKit's `libwebrtc` crate)
//! for the connection, Opus and audio processing; cpal for microphone and speakers.
//!
//! The server's relay always sends the offer; this engine only answers. Our own audio path:
//! mic -> 48 kHz frames -> echo cancellation / noise suppression / gain (APM) -> gate -> WebRTC.
//! Remote audio: one decoded stream per person -> per-person gain -> mixer -> APM reverse -> speakers.
pub mod appaudio;
pub mod audio;
pub mod dsp;
pub mod screen;
pub mod share;

use audio::{Ring, StreamHandle};
use dsp::{level_db, Gate, GateMode, Mixer, FRAME, RATE};
use nnnoiseless::DenoiseState;
use futures_util::StreamExt;
use libwebrtc::audio_frame::AudioFrame;
use libwebrtc::audio_source::native::NativeAudioSource;
use libwebrtc::audio_source::AudioSourceOptions;
use libwebrtc::audio_stream::native::NativeAudioStream;
use libwebrtc::media_stream_track::MediaStreamTrack;
use libwebrtc::native::apm::AudioProcessingModule;
use libwebrtc::peer_connection::{AnswerOptions, IceGatheringState, PeerConnection, PeerConnectionState};
use libwebrtc::peer_connection_factory::native::PeerConnectionFactoryExt;
use libwebrtc::peer_connection_factory::{ContinualGatheringPolicy, PeerConnectionFactory, RtcConfiguration};
use libwebrtc::rtp_sender::RtpSender;
use libwebrtc::session_description::{SdpType, SessionDescription};
use libwebrtc::stats::RtcStats;
use parking_lot::Mutex;
use serde::{Deserialize, Serialize};
use std::borrow::Cow;
use std::collections::{HashMap, VecDeque};
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::{Arc, OnceLock};
use std::time::{Duration, Instant};

/// Options from the voice settings (same field names as the web client's EngineOptions).
#[derive(Deserialize, Serialize, Clone, Debug, Default, PartialEq)]
#[serde(rename_all = "camelCase", default)]
pub struct Options {
    pub input_device: String,
    pub output_device: String,
    pub echo_cancellation: bool,
    pub noise_suppression: bool,
    pub auto_gain: bool,
    pub music_mode: bool,
    pub bitrate_kbps: u32,
    pub test_tone: bool,
    /// Input volume (mic boost), 0.25..4; 0 / missing = 1 (100%).
    pub input_gain: f32,
}

impl Options {
    fn channels(&self) -> usize {
        if self.music_mode { 2 } else { 1 }
    }
    fn processing(&self) -> bool {
        !self.music_mode && (self.echo_cancellation || self.noise_suppression || self.auto_gain)
    }
}

#[derive(Debug, Clone)]
pub enum Event {
    /// Microphone level in dBFS, about 20 times a second.
    Level(f32),
    /// The connection or an audio device failed for good.
    Failed(String),
    /// Something changed that the user should know about, but the call goes on
    /// (e.g. the headset was unplugged and the speakers took over).
    Notice(String),
    /// The outgoing gate opened or closed (you're heard / not heard).
    Gate(bool),
}

pub type Emit = Arc<dyn Fn(Event) + Send + Sync>;

/// Where remote audio goes.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Output {
    /// The speaker or headphones.
    Device,
    /// Nowhere, but measured (tests, headless checks): see `Engine::output_level`.
    Null,
    /// No playback at all (mic test).
    None,
}

#[derive(Serialize, Default, Clone, Debug)]
#[serde(rename_all = "camelCase")]
pub struct Stats {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub rtt_ms: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub loss_pct: Option<f32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub jitter_ms: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub send_kbps: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub recv_kbps: Option<u32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub path: Option<String>,
    pub input: String,
    pub output: String,
}

fn runtime() -> &'static tokio::runtime::Runtime {
    static RT: OnceLock<tokio::runtime::Runtime> = OnceLock::new();
    RT.get_or_init(|| tokio::runtime::Builder::new_multi_thread().worker_threads(2).thread_name("decibel-voice-rt").enable_all().build().expect("voice runtime"))
}

fn factory() -> &'static PeerConnectionFactory {
    static F: OnceLock<PeerConnectionFactory> = OnceLock::new();
    F.get_or_init(PeerConnectionFactory::default)
}

/// APM is used from the send thread (mic) and the play thread (speaker reference for echo cancellation).
struct Apm(AudioProcessingModule);
unsafe impl Send for Apm {}

struct Inner {
    emit: Emit,
    opts: Mutex<Options>,
    gate: Mutex<Gate>,
    /// RNNoise state (strong noise suppression + speech probability); None in music mode or when off.
    denoise: Mutex<Option<Box<DenoiseState<'static>>>>,
    running: AtomicBool,
    mixer: Mutex<Mixer>,
    cap: Ring,
    out: Ring,
    apm: Mutex<Option<Apm>>,
    pc: Mutex<Option<PeerConnection>>,
    source: Mutex<Option<NativeAudioSource>>,
    sender: Mutex<Option<RtpSender>>,
    input: Mutex<Option<StreamHandle>>,
    output: Mutex<Option<StreamHandle>>,
    last: Mutex<(Instant, u64, u64)>,
    output_mode: Output,
    null_level: Mutex<f32>,
    /// A lost device is being replaced (one recovery at a time).
    recovering: AtomicBool,
    /// The reader task per receiving transceiver (mid).
    readers: Mutex<HashMap<String, Reader>>,
    reader_gen: AtomicU64,
}

struct Reader {
    token: String,
    gen: u64,
    task: tokio::task::JoinHandle<()>,
}

pub struct Engine {
    inner: Arc<Inner>,
}

impl Engine {
    /// Start audio. `with_output` = false is the mic test (level events only).
    pub fn new(opts: Options, emit: Emit, output: Output) -> Result<Engine, String> {
        let with_output = output != Output::None;
        let inner = Arc::new(Inner {
            emit,
            opts: Mutex::new(opts.clone()),
            gate: Mutex::new(Gate::new(60, 400)),
            denoise: Mutex::new(None),
            running: AtomicBool::new(true),
            mixer: Mutex::new(Mixer::new(200)),
            cap: Arc::new(Mutex::new(VecDeque::new())),
            out: Arc::new(Mutex::new(VecDeque::new())),
            apm: Mutex::new(None),
            pc: Mutex::new(None),
            source: Mutex::new(None),
            sender: Mutex::new(None),
            input: Mutex::new(None),
            output: Mutex::new(None),
            last: Mutex::new((Instant::now(), 0, 0)),
            output_mode: output,
            null_level: Mutex::new(-100.0),
            recovering: AtomicBool::new(false),
            readers: Mutex::new(HashMap::new()),
            reader_gen: AtomicU64::new(0),
        });
        let e = Engine { inner };
        e.inner.reset_apm();
        e.inner.open_devices(true, output == Output::Device)?;
        let i = e.inner.clone();
        std::thread::Builder::new().name("decibel-voice-send".into()).spawn(move || send_loop(i)).map_err(|e| e.to_string())?;
        if with_output {
            let i = e.inner.clone();
            std::thread::Builder::new().name("decibel-voice-play".into()).spawn(move || play_loop(i)).map_err(|e| e.to_string())?;
        }
        if output == Output::Null {
            let i = e.inner.clone();
            std::thread::Builder::new().name("decibel-voice-null".into()).spawn(move || null_sink(i)).map_err(|e| e.to_string())?;
        }
        Ok(e)
    }

    /// Answer the relay's offer (creates the connection on the first call).
    pub async fn answer(&self, sdp: String) -> Result<String, String> {
        let i = self.inner.clone();
        runtime().spawn(async move { i.answer(sdp).await }).await.map_err(|e| e.to_string())?
    }

    /// Open or close the outgoing audio (push-to-talk, mute).
    pub fn set_transmit(&self, on: bool) {
        self.set_gate(if on { GateMode::Open } else { GateMode::Closed });
    }

    /// Gate mode: open, closed, or voice activity (decided here per 10 ms frame, with look-ahead).
    pub fn set_gate(&self, mode: GateMode) {
        self.inner.gate.lock().mode = mode;
    }

    pub fn set_deafened(&self, on: bool) {
        self.inner.mixer.lock().deafened = on;
    }

    /// Voice clips: keep the last `secs` seconds (None = stop and forget them). Only while on, on this device.
    pub fn clip_keep(&self, secs: Option<u32>) {
        self.inner.mixer.lock().clip_keep(secs);
    }
    /// Who may be in my clips: tokens of people who allow voice clips, plus dsp::SELF when I do.
    pub fn clip_allow(&self, tokens: Vec<String>) {
        self.inner.mixer.lock().clip_allow(&tokens);
    }
    /// The kept clip as a WAV file (empty when not keeping).
    pub fn clip_wav(&self) -> Vec<u8> {
        let s = self.inner.mixer.lock().clip_take();
        if s.is_empty() { vec![] } else { dsp::wav(&s) }
    }

    /// Extra sound to play with the voices (a screen share's sound), keyed like a person ("share:<token>").
    /// Goes through the same mixer: echo cancellation knows it, deafen silences it, set_volume works.
    pub fn push_extra(&self, key: &str, s: &[i16]) {
        self.inner.mixer.lock().push(key, s);
    }
    pub fn remove_extra(&self, key: &str) {
        self.inner.mixer.lock().remove(key);
    }

    pub fn set_volume(&self, token: &str, gain: f32) {
        self.inner.mixer.lock().set_gain(token, gain.clamp(0.0, 2.0));
    }

    /// Apply new options: reopens devices, processing and the send track only when needed.
    pub fn update(&self, o: Options) -> Result<(), String> {
        let old = std::mem::replace(&mut *self.inner.opts.lock(), o.clone());
        if old.input_device != o.input_device || old.music_mode != o.music_mode {
            self.inner.cap.lock().clear();
            self.inner.open_devices(true, false)?;
        }
        if self.inner.output_mode == Output::Device && old.output_device != o.output_device {
            self.inner.open_devices(false, true)?;
        }
        if old.echo_cancellation != o.echo_cancellation || old.noise_suppression != o.noise_suppression || old.auto_gain != o.auto_gain || old.music_mode != o.music_mode {
            self.inner.reset_apm();
        }
        if old.music_mode != o.music_mode && self.inner.pc.lock().is_some() {
            self.inner.new_send_track(&o)?;
        }
        self.inner.apply_bitrate();
        Ok(())
    }

    pub async fn stats(&self) -> Stats {
        let i = self.inner.clone();
        runtime().spawn(async move { i.stats().await }).await.unwrap_or_default()
    }

    /// Samples ever received from a person (debug, tests).
    pub fn received(&self, token: &str) -> u64 {
        self.inner.mixer.lock().received(token)
    }

    /// Bytes buffered for a person (debug).
    pub fn buffered_ms(&self, token: &str) -> usize {
        self.inner.mixer.lock().buffered_ms(token)
    }

    /// Level of what reached the null output over the last 100 ms (Output::Null only).
    pub fn output_level(&self) -> f32 {
        *self.inner.null_level.lock()
    }

    pub fn connection_state(&self) -> String {
        self.inner.pc.lock().as_ref().map(|p| format!("{:?}", p.connection_state())).unwrap_or_else(|| "none".into())
    }

    pub fn close(&self) {
        self.inner.running.store(false, Ordering::Relaxed);
        if let Some(pc) = self.inner.pc.lock().take() {
            pc.close();
        }
        for (_, r) in self.inner.readers.lock().drain() {
            r.task.abort();
        }
        self.inner.input.lock().take();
        self.inner.output.lock().take();
        self.inner.source.lock().take();
        self.inner.sender.lock().take();
    }
}

impl Drop for Engine {
    fn drop(&mut self) {
        self.close();
    }
}

impl Inner {
    fn reset_apm(&self) {
        let o = self.opts.lock().clone();
        *self.denoise.lock() = if o.noise_suppression && !o.music_mode { Some(DenoiseState::new()) } else { None };
        *self.apm.lock() = if o.processing() {
            Some(Apm(AudioProcessingModule::new(o.echo_cancellation, o.auto_gain, true, o.noise_suppression)))
        } else {
            None
        };
    }

    fn open_devices(self: &Arc<Self>, input: bool, output: bool) -> Result<(), String> {
        let o = self.opts.lock().clone();
        if input && !o.test_tone {
            self.input.lock().take();
            *self.input.lock() = Some(audio::open_input(&o.input_device, o.channels(), self.cap.clone(), self.device_lost(true))?);
        } else if input {
            self.input.lock().take();
        }
        if output {
            self.output.lock().take();
            *self.output.lock() = Some(audio::open_output(&o.output_device, self.out.clone(), self.device_lost(false))?);
        }
        Ok(())
    }

    /// Error callback for one side. A device that goes away (headset unplugged) must not end the
    /// call or block anything: a background thread reopens that side, falling back to the next
    /// device (chosen -> sound server -> default), and the call goes on. Only when nothing works
    /// for ~30 s does the call fail.
    fn device_lost(self: &Arc<Self>, input: bool) -> Arc<dyn Fn(String) + Send + Sync> {
        let me = Arc::downgrade(self);
        Arc::new(move |e: String| {
            let Some(i) = me.upgrade() else { return };
            log::warn!("audio device ({}): {e}", if input { "input" } else { "output" });
            if !i.running.load(Ordering::Relaxed) || i.recovering.swap(true, Ordering::AcqRel) {
                return;
            }
            let me2 = Arc::downgrade(&i);
            drop(i);
            let _ = std::thread::Builder::new().name("decibel-audio-recover".into()).spawn(move || recover(me2, input));
        })
    }
    fn new_source(&self, o: &Options) -> NativeAudioSource {
        let s = NativeAudioSource::new(AudioSourceOptions { echo_cancellation: false, noise_suppression: false, auto_gain_control: false }, RATE, o.channels() as u32, 100);
        *self.source.lock() = Some(s.clone());
        s
    }

    fn new_send_track(&self, o: &Options) -> Result<(), String> {
        let src = self.new_source(o);
        let track = factory().create_audio_track("mic", src);
        if let Some(s) = self.sender.lock().as_ref() {
            s.set_track(Some(MediaStreamTrack::Audio(track))).map_err(|e| e.message)?;
        }
        Ok(())
    }

    fn apply_bitrate(&self) {
        let kbps = { let o = self.opts.lock(); if o.music_mode { 510 } else { o.bitrate_kbps.clamp(8, 510) } };
        if let Some(s) = self.sender.lock().as_ref() {
            let mut p = s.parameters();
            for e in p.encodings.iter_mut() {
                e.max_bitrate = Some(kbps as u64 * 1000);
            }
            let _ = s.set_parameters(p);
        }
    }

    async fn answer(self: Arc<Self>, sdp: String) -> Result<String, String> {
        let offer = SessionDescription::parse(&sdp, SdpType::Offer).map_err(|e| format!("bad offer: {e:?}"))?;
        let existing = self.pc.lock().clone();
        let pc = match existing {
            Some(pc) => {
                pc.set_remote_description(offer).await.map_err(|e| e.message)?;
                pc
            }
            None => {
                let mut cfg = RtcConfiguration::default();
                cfg.continual_gathering_policy = ContinualGatheringPolicy::GatherOnce;
                let pc = factory().create_peer_connection(cfg).map_err(|e| e.message)?;
                let me = Arc::downgrade(&self);
                pc.on_track(Some(Box::new(move |ev| {
                    let Some(i) = me.upgrade() else { return };
                    let MediaStreamTrack::Audio(t) = ev.track else { return };
                    let token = ev.streams.first().map(|s| s.id()).unwrap_or_else(|| t.id());
                    // on_track fires again for a reused transceiver after every renegotiation (people
                    // joining/leaving). Exactly one reader per track, and one track per person:
                    // several readers on one track multiplied that person's audio (buffer overflow,
                    // choppy or missing sound) and an old reader ending removed the current buffer.
                    // Key = the transceiver's mid: track ids are NOT unique (a reused transceiver keeps
                    // the first track id, e.g. carol arrives as "a-alice"), mids are.
                    let track_id = ev.transceiver.mid().unwrap_or_else(|| t.id());
                    // Always replace: on_track fires again after renegotiations, possibly with a new
                    // track object; a reader left on the old one hears nothing (one-way audio).
                    // Also drop the person's reader on any other transceiver.
                    let mut readers = i.readers.lock();
                    let stale: Vec<String> = readers.iter().filter(|(k, r)| **k == track_id || r.token == token).map(|(k, _)| k.clone()).collect();
                    for k in stale {
                        if let Some(r) = readers.remove(&k) {
                            r.task.abort();
                            if r.token != token {
                                i.mixer.lock().remove(&r.token);
                            }
                        }
                    }
                    let gen = i.reader_gen.fetch_add(1, Ordering::Relaxed);
                    let i2 = i.clone();
                    let (tok2, tid2) = (token.clone(), track_id.clone());
                    let task = runtime().spawn(async move {
                        let mut st = NativeAudioStream::new(t, RATE as i32, 2);
                        while let Some(f) = st.next().await {
                            if !i2.running.load(Ordering::Relaxed) {
                                break;
                            }
                            i2.mixer.lock().push(&tok2, &f.data);
                        }
                        // Only clean up if this reader is still the current one for its track.
                        let mut rs = i2.readers.lock();
                        if rs.get(&tid2).is_some_and(|r| r.gen == gen) {
                            rs.remove(&tid2);
                            i2.mixer.lock().remove(&tok2);
                        }
                    });
                    readers.insert(track_id, Reader { token, gen, task });
                })));
                let me = Arc::downgrade(&self);
                pc.on_connection_state_change(Some(Box::new(move |s| {
                    if s == PeerConnectionState::Failed {
                        if let Some(i) = me.upgrade() {
                            (i.emit)(Event::Failed("The voice connection failed. The server may not be reachable over UDP.".into()));
                        }
                    }
                })));
                pc.set_remote_description(offer).await.map_err(|e| e.message)?;
                let o = self.opts.lock().clone();
                let src = self.new_source(&o);
                let track = factory().create_audio_track("mic", src);
                let sender = pc.add_track(MediaStreamTrack::Audio(track), &["mic"]).map_err(|e| e.message)?;
                *self.sender.lock() = Some(sender);
                *self.pc.lock() = Some(pc.clone());
                pc
            }
        };
        let ans = pc.create_answer(AnswerOptions::default()).await.map_err(|e| e.message)?;
        pc.set_local_description(ans).await.map_err(|e| e.message)?;
        self.apply_bitrate();
        let deadline = Instant::now() + Duration::from_secs(3);
        while pc.ice_gathering_state() != IceGatheringState::Complete && Instant::now() < deadline {
            tokio::time::sleep(Duration::from_millis(20)).await;
        }
        pc.current_local_description().map(|d| d.to_string()).ok_or_else(|| "no local description".into())
    }

    async fn stats(&self) -> Stats {
        let mut out = Stats {
            input: self.input.lock().as_ref().map(|s| s.info.clone()).unwrap_or_else(|| if self.opts.lock().test_tone { "test tone".into() } else { "none".into() }),
            output: self.output.lock().as_ref().map(|s| s.info.clone()).unwrap_or_else(|| "none".into()),
            ..Default::default()
        };
        let Some(pc) = self.pc.lock().clone() else { return out };
        let Ok(all) = pc.get_stats().await else { return out };
        let (mut sent, mut recv, mut lost, mut got, mut jitter) = (0u64, 0u64, 0i64, 0u64, 0f64);
        let mut locals = std::collections::HashMap::new();
        let mut remotes = std::collections::HashMap::new();
        let mut pair = None;
        for s in &all {
            match s {
                RtcStats::CandidatePair(c) if c.candidate_pair.nominated => {
                    sent = c.candidate_pair.bytes_sent;
                    recv = c.candidate_pair.bytes_received;
                    out.rtt_ms = Some((c.candidate_pair.current_round_trip_time * 1000.0) as u32);
                    pair = Some((c.candidate_pair.local_candidate_id.clone(), c.candidate_pair.remote_candidate_id.clone()));
                }
                RtcStats::InboundRtp(r) => {
                    lost += r.received.packets_lost.max(0);
                    got += r.received.packets_received;
                    jitter = jitter.max(r.received.jitter);
                }
                RtcStats::LocalCandidate(l) => { locals.insert(l.rtc.id.clone(), format!("{:?} {}", l.local_candidate.candidate_type, l.local_candidate.address)); }
                RtcStats::RemoteCandidate(r) => { remotes.insert(r.rtc.id.clone(), format!("{}:{}", r.remote_candidate.address, r.remote_candidate.port)); }
                _ => {}
            }
        }
        if let Some((l, r)) = pair {
            out.path = Some(format!("{} -> {}", locals.get(&l).cloned().unwrap_or_default(), remotes.get(&r).cloned().unwrap_or_default()));
        }
        let mut last = self.last.lock();
        let dt = last.0.elapsed().as_secs_f64();
        if last.1 > 0 && dt > 0.2 {
            out.send_kbps = Some(((sent.saturating_sub(last.1)) as f64 * 8.0 / 1000.0 / dt) as u32);
            out.recv_kbps = Some(((recv.saturating_sub(last.2)) as f64 * 8.0 / 1000.0 / dt) as u32);
        }
        *last = (Instant::now(), sent, recv);
        if got as i64 + lost > 0 {
            out.loss_pct = Some(((lost as f64 / (got as i64 + lost) as f64) * 1000.0).round() as f32 / 10.0);
        }
        out.jitter_ms = Some((jitter * 1000.0) as u32);
        out
    }
}

/// Mic (or test tone) -> processing -> level -> gate -> WebRTC, in 10 ms frames.
fn send_loop(i: Arc<Inner>) {
    let mut phase = 0f32;
    let mut next = Instant::now();
    let mut n = 0u32;
    let mut levels = 0f32;
    while i.running.load(Ordering::Relaxed) {
        let o = i.opts.lock().clone();
        let ch = o.channels();
        let mut frame = vec![0i16; FRAME * ch];
        if o.test_tone {
            let now = Instant::now();
            if now < next {
                std::thread::sleep(next - now);
            }
            next = (next + Duration::from_millis(10)).max(Instant::now() - Duration::from_millis(50));
            for f in frame.chunks_mut(ch) {
                let v = (phase.sin() * 6000.0) as i16;
                f.iter_mut().for_each(|s| *s = v);
                phase = (phase + 2.0 * std::f32::consts::PI * 440.0 / RATE as f32) % (2.0 * std::f32::consts::PI);
            }
        } else {
            let mut q = i.cap.lock();
            if q.len() < frame.len() {
                drop(q);
                std::thread::sleep(Duration::from_millis(2));
                continue;
            }
            for (d, s) in frame.iter_mut().zip(q.drain(..FRAME * ch)) {
                *d = s;
            }
        }
        if let Some(apm) = i.apm.lock().as_mut() {
            let _ = apm.0.process_stream(&mut frame, RATE as i32, ch as i32);
        }
        // RNNoise: strong noise removal plus a speech probability for the voice gate (mono only).
        let mut speech_prob = 1.0f32;
        if ch == 1 {
            if let Some(dn) = i.denoise.lock().as_mut() {
                let input: Vec<f32> = frame.iter().map(|&s| s as f32).collect();
                let mut out = vec![0f32; FRAME];
                speech_prob = dn.process_frame(&mut out, &input);
                for (d, v) in frame.iter_mut().zip(out) {
                    *d = v.clamp(-32768.0, 32767.0) as i16;
                }
            }
        }
        dsp::boost(&mut frame, o.input_gain);
        let lvl = level_db(&frame);
        levels = levels.max(lvl);
        n += 1;
        if n % 5 == 0 {
            (i.emit)(Event::Level(levels));
            levels = -100.0;
        }
        let frame = {
            let mut g = i.gate.lock();
            let speech = match g.mode {
                // Loud enough, and RNNoise thinks it's a voice (very loud sounds pass anyway).
                GateMode::Vad { threshold_db } => lvl >= threshold_db && (speech_prob >= 0.3 || lvl >= threshold_db + 15.0),
                _ => false,
            };
            let was = g.open;
            let out = g.process(frame, speech);
            if g.open != was {
                (i.emit)(Event::Gate(g.open));
            }
            out
        };
        {
            // voice clips: what the others hear of me, only when I allow it
            let mut m = i.mixer.lock();
            if m.clip_wants_self() {
                if ch == 2 {
                    m.push(dsp::SELF, &frame);
                } else {
                    let st: Vec<i16> = frame.iter().flat_map(|&v| [v, v]).collect();
                    m.push(dsp::SELF, &st);
                }
            }
        }
        let src = i.source.lock().clone();
        if let Some(src) = src {
            if src.num_channels() as usize == ch {
                let f = AudioFrame { data: Cow::Owned(frame), sample_rate: RATE, num_channels: ch as u32, samples_per_channel: FRAME as u32 };
                let _ = runtime().block_on(src.capture_frame(&f));
            }
        }
    }
}

/// Mixer -> echo-cancellation reference -> speakers, keeping about 40 ms queued.
fn play_loop(i: Arc<Inner>) {
    let mut frame = [0i16; FRAME * 2];
    while i.running.load(Ordering::Relaxed) {
        if i.out.lock().len() >= FRAME * 2 * 4 {
            std::thread::sleep(Duration::from_millis(2));
            continue;
        }
        i.mixer.lock().mix(&mut frame);
        if let Some(apm) = i.apm.lock().as_mut() {
            let mut r = frame;
            let _ = apm.0.process_reverse_stream(&mut r, RATE as i32, 2);
        }
        i.out.lock().extend(frame.iter().copied());
    }
}

/// Input and output devices for the settings page.
pub fn devices() -> audio::Devices {
    audio::devices()
}

/// Consumes the mixed output in real time and measures it (Output::Null).
fn null_sink(i: Arc<Inner>) {
    let mut next = Instant::now();
    let mut acc: Vec<i16> = Vec::with_capacity(FRAME * 2 * 10);
    while i.running.load(Ordering::Relaxed) {
        next += Duration::from_millis(10);
        let now = Instant::now();
        if next > now {
            std::thread::sleep(next - now);
        }
        let mut q = i.out.lock();
        let n = q.len().min(FRAME * 2);
        acc.extend(q.drain(..n));
        drop(q);
        if acc.len() >= FRAME * 2 * 10 {
            *i.null_level.lock() = level_db(&acc);
            acc.clear();
        }
    }
}

fn recover(me: std::sync::Weak<Inner>, input: bool) {
    let what = if input { "microphone" } else { "speaker or headset" };
    for attempt in 0..15 {
        std::thread::sleep(std::time::Duration::from_millis(if attempt == 0 { 400 } else { 2000 }));
        let Some(i) = me.upgrade() else { return };
        if !i.running.load(Ordering::Relaxed) {
            return;
        }
        let r = i.open_devices(input, !input);
        let info = if input { i.input.lock().as_ref().map(|h| h.info.clone()) } else { i.output.lock().as_ref().map(|h| h.info.clone()) };
        match r {
            Ok(()) => {
                i.recovering.store(false, Ordering::Release);
                let name = device_name(&info.unwrap_or_default());
                (i.emit)(Event::Notice(format!("Your {what} went away. Now using {}.", if name.is_empty() { "the default device".into() } else { name })));
                return;
            }
            Err(e) => log::warn!("reopen {what} (try {}): {e}", attempt + 1),
        }
    }
    if let Some(i) = me.upgrade() {
        i.recovering.store(false, Ordering::Release);
        if i.running.load(Ordering::Relaxed) {
            (i.emit)(Event::Failed(format!("No {what} works any more. Plug one in and join again.")));
        }
    }
}

/// "Headset (USB) 48000 Hz 2ch F32" -> "Headset (USB)" (the stream info format from audio.rs).
fn device_name(info: &str) -> String {
    let mut parts = info.rsplitn(4, ' '); // fmt, "2ch", "Hz", "name rate"
    let (_, _, _, rest) = (parts.next(), parts.next(), parts.next(), parts.next());
    rest.and_then(|r| r.rsplit_once(' ')).map(|(n, _)| n.to_string()).unwrap_or_else(|| info.to_string())
}

#[cfg(test)]
mod recover_tests {
    #[test]
    fn device_names_from_stream_info() {
        assert_eq!(super::device_name("Headset (USB Audio) 48000 Hz 2ch F32"), "Headset (USB Audio)");
        assert_eq!(super::device_name("pulse 44100 Hz 1ch I16"), "pulse");
        assert_eq!(super::device_name("odd"), "odd");
    }
}
