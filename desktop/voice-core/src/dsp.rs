//! Small, testable audio helpers: level meter, linear resampler, channel mapping, the mixer.
use std::collections::{HashMap, VecDeque};

pub const RATE: u32 = 48_000;
/// Samples per channel in one 10 ms frame at 48 kHz.
pub const FRAME: usize = 480;

/// RMS level of i16 samples in dBFS (-100..0).
pub fn level_db(s: &[i16]) -> f32 {
    if s.is_empty() {
        return -100.0;
    }
    let sum: f64 = s.iter().map(|&v| (v as f64 / 32768.0).powi(2)).sum();
    let rms = (sum / s.len() as f64).sqrt();
    if rms <= 1e-5 {
        -100.0
    } else {
        (20.0 * rms.log10()).max(-100.0) as f32
    }
}

/// Input volume (mic boost): multiplies the frame by `gain` (clamped to 0.25..4). Above 90% of full
/// scale a soft knee squeezes peaks instead of clipping them, so a boosted voice doesn't crackle.
pub fn boost(frame: &mut [i16], gain: f32) {
    let g = if gain > 0.0 { gain.clamp(0.25, 4.0) } else { 1.0 };
    if (g - 1.0).abs() < 1e-3 {
        return;
    }
    for s in frame.iter_mut() {
        let y = *s as f32 / 32768.0 * g;
        let a = y.abs();
        let out = if a <= 0.9 { a } else { 0.9 + 0.1 * ((a - 0.9) / 0.1).tanh() };
        *s = (out.copysign(y) * 32767.0) as i16;
    }
}

pub fn f32_to_i16(v: f32) -> i16 {
    (v.clamp(-1.0, 1.0) * 32767.0) as i16
}

/// Linear resampler for interleaved audio with a fixed channel count.
pub struct Resampler {
    from: u32,
    to: u32,
    ch: usize,
    pos: f64,
    last: Vec<f32>,
}

impl Resampler {
    pub fn new(from: u32, to: u32, ch: usize) -> Self {
        Self { from, to, ch, pos: 0.0, last: vec![0.0; ch] }
    }
    /// Resample one block; keeps state between calls so blocks join without clicks.
    pub fn process(&mut self, input: &[f32], out: &mut Vec<f32>) {
        let ch = self.ch;
        if self.from == self.to {
            out.extend_from_slice(input);
            return;
        }
        let frames = input.len() / ch;
        let step = self.from as f64 / self.to as f64;
        // Position is relative to the previous block's last frame (index -1 = self.last).
        while self.pos < frames as f64 {
            let i = self.pos.floor() as isize;
            let t = (self.pos - i as f64) as f32;
            for c in 0..ch {
                let a = if i < 0 { self.last[c] } else { input[i as usize * ch + c] };
                let b = if i + 1 >= frames as isize { a } else { input[(i + 1) as usize * ch + c] };
                out.push(a + (b - a) * t);
            }
            self.pos += step;
        }
        self.pos -= frames as f64;
        if frames > 0 {
            for c in 0..ch {
                self.last[c] = input[(frames - 1) * ch + c];
            }
        }
    }
}

/// Map interleaved audio between channel counts (downmix to mono averages, upmix copies).
pub fn remap(input: &[f32], from: usize, to: usize, out: &mut Vec<f32>) {
    if from == to {
        out.extend_from_slice(input);
        return;
    }
    for f in input.chunks_exact(from) {
        if to == 1 {
            out.push(f.iter().sum::<f32>() / from as f32);
        } else if from == 1 {
            out.extend(std::iter::repeat(f[0]).take(to));
        } else {
            for c in 0..to {
                out.push(f[c.min(from - 1)]);
            }
        }
    }
}

/// One remote person's decoded audio waiting to be played (stereo, 48 kHz).
struct PeerBuf {
    q: VecDeque<i16>,
    gain: f32,
}

/// Mixes everyone's audio into 10 ms stereo frames. Keeps at most `max_ms` per person (drops the oldest).
pub struct Mixer {
    peers: HashMap<String, PeerBuf>,
    gains: HashMap<String, f32>,
    pub deafened: bool,
    max_samples: usize,
    /// Peers start playing once this much is buffered (smooths the start).
    prefill: usize,
    started: HashMap<String, bool>,
    received: HashMap<String, u64>,
    /// Voice clips: while on, the last seconds of the people who allow it (and SELF if I do).
    clip: Option<ClipRec>,
}

/// My own voice in the clip mix (never played back).
pub const SELF: &str = "@self";

struct ClipRec {
    allowed: std::collections::HashSet<String>,
    ring: VecDeque<i16>,
    max: usize,
}

impl Mixer {
    pub fn new(max_ms: usize) -> Self {
        Self { peers: HashMap::new(), gains: HashMap::new(), deafened: false, max_samples: max_ms * RATE as usize / 1000 * 2, prefill: FRAME * 2 * 3, started: HashMap::new(), received: HashMap::new(), clip: None }
    }
    pub fn set_gain(&mut self, token: &str, g: f32) {
        self.gains.insert(token.to_string(), g);
        if let Some(p) = self.peers.get_mut(token) {
            p.gain = g;
        }
    }
    /// Add decoded audio for a person (interleaved stereo i16).
    pub fn push(&mut self, token: &str, s: &[i16]) {
        *self.received.entry(token.to_string()).or_insert(0) += s.len() as u64;
        let gain = *self.gains.get(token).unwrap_or(&1.0);
        let p = self.peers.entry(token.to_string()).or_insert_with(|| PeerBuf { q: VecDeque::new(), gain });
        p.q.extend(s.iter().copied());
        while p.q.len() > self.max_samples {
            p.q.pop_front();
        }
    }
    /// Start keeping the last `secs` of voice clips (who may be in them: `allow`). Off = None.
    pub fn clip_keep(&mut self, secs: Option<u32>) {
        match secs {
            None => {
                self.clip = None;
                self.remove(SELF);
            }
            Some(s) => {
                let max = s.clamp(5, 60) as usize * RATE as usize * 2;
                match self.clip.as_mut() {
                    Some(c) => c.max = max,
                    None => self.clip = Some(ClipRec { allowed: Default::default(), ring: VecDeque::with_capacity(max), max }),
                }
            }
        }
    }
    /// Who may be in clips (people who turned on "Allow voice clips"; SELF for me).
    pub fn clip_allow(&mut self, tokens: &[String]) {
        if let Some(c) = self.clip.as_mut() {
            c.allowed = tokens.iter().cloned().collect();
        }
    }
    pub fn clip_on(&self) -> bool {
        self.clip.is_some()
    }
    pub fn clip_wants_self(&self) -> bool {
        self.clip.as_ref().is_some_and(|c| c.allowed.contains(SELF))
    }
    /// A copy of what was kept (interleaved stereo i16).
    pub fn clip_take(&self) -> Vec<i16> {
        self.clip.as_ref().map(|c| c.ring.iter().copied().collect()).unwrap_or_default()
    }

    pub fn remove(&mut self, token: &str) {
        self.peers.remove(token);
        self.started.remove(token);
    }
    /// Samples ever received from token (debug and tests: who hears whom).
    pub fn received(&self, token: &str) -> u64 {
        self.received.get(token).copied().unwrap_or(0)
    }
    pub fn buffered_ms(&self, token: &str) -> usize {
        self.peers.get(token).map(|p| p.q.len() / 2 * 1000 / RATE as usize).unwrap_or(0)
    }
    /// Mix the next 10 ms (960 interleaved stereo samples).
    pub fn mix(&mut self, out: &mut [i16; FRAME * 2]) {
        let mut acc = [0f32; FRAME * 2];
        let mut clip_acc = [0f32; FRAME * 2];
        let clip_allowed = self.clip.as_ref().map(|c| &c.allowed);
        for (tok, p) in self.peers.iter_mut() {
            let me = tok == SELF;
            let st = self.started.entry(tok.clone()).or_insert(false);
            if !*st {
                if p.q.len() < self.prefill {
                    continue;
                }
                *st = true;
            }
            if p.q.is_empty() {
                *st = false; // ran dry: wait for a little buffer again
                continue;
            }
            let in_clip = clip_allowed.is_some_and(|a| a.contains(tok));
            for (a, c) in acc.iter_mut().zip(clip_acc.iter_mut()) {
                match p.q.pop_front() {
                    Some(v) => {
                        if !me {
                            *a += v as f32 * p.gain; // my own voice is never played back
                        }
                        if in_clip {
                            *c += v as f32;
                        }
                    }
                    None => break,
                }
            }
        }
        for (o, a) in out.iter_mut().zip(acc.iter()) {
            *o = if self.deafened { 0 } else { a.clamp(-32768.0, 32767.0) as i16 };
        }
        if let Some(c) = self.clip.as_mut() {
            c.ring.extend(clip_acc.iter().map(|a| a.clamp(-32768.0, 32767.0) as i16));
            while c.ring.len() > c.max {
                c.ring.pop_front();
            }
        }
    }
}

/// 16-bit stereo 48 kHz WAV file bytes.
pub fn wav(samples: &[i16]) -> Vec<u8> {
    let data = (samples.len() * 2) as u32;
    let mut b = Vec::with_capacity(44 + data as usize);
    b.extend_from_slice(b"RIFF");
    b.extend_from_slice(&(36 + data).to_le_bytes());
    b.extend_from_slice(b"WAVEfmt ");
    b.extend_from_slice(&16u32.to_le_bytes());
    b.extend_from_slice(&1u16.to_le_bytes());
    b.extend_from_slice(&2u16.to_le_bytes());
    b.extend_from_slice(&RATE.to_le_bytes());
    b.extend_from_slice(&(RATE * 4).to_le_bytes());
    b.extend_from_slice(&4u16.to_le_bytes());
    b.extend_from_slice(&16u16.to_le_bytes());
    b.extend_from_slice(b"data");
    b.extend_from_slice(&data.to_le_bytes());
    for s in samples {
        b.extend_from_slice(&s.to_le_bytes());
    }
    b
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn clips_keep_only_allowed_voices() {
        let mut m = Mixer::new(200);
        m.prefill = 0;
        let mut out = [0i16; FRAME * 2];
        // not keeping: nothing recorded
        m.push("bob", &[1000; FRAME * 2]);
        m.mix(&mut out);
        assert!(m.clip_take().is_empty());
        m.clip_keep(Some(5));
        m.clip_allow(&["bob".into(), SELF.into()]);
        assert!(m.clip_wants_self());
        m.push("bob", &[1000; FRAME * 2]);
        m.push("carol", &[500; FRAME * 2]); // didn't allow clips
        m.push(SELF, &[200; FRAME * 2]);
        m.mix(&mut out);
        assert_eq!(out[0], 1500, "playback: bob + carol, never my own voice");
        let c = m.clip_take();
        assert_eq!(c.len(), FRAME * 2);
        assert_eq!(c[0], 1200, "clip: bob + me, not carol");
        // the ring keeps only the last 5 s
        for _ in 0..700 {
            m.mix(&mut out);
        }
        assert_eq!(m.clip_take().len(), 5 * RATE as usize * 2);
        m.clip_keep(None);
        assert!(m.clip_take().is_empty() && !m.clip_on());
    }

    #[test]
    fn wav_header() {
        let w = wav(&[1, -1, 2, -2]);
        assert_eq!(&w[0..4], b"RIFF");
        assert_eq!(w.len(), 44 + 8);
        assert_eq!(u32::from_le_bytes([w[40], w[41], w[42], w[43]]), 8);
    }

    #[test]
    fn boost_gain_and_soft_limit() {
        let mut f = vec![1000i16; 4];
        boost(&mut f, 2.0);
        assert!((f[0] as i32 - 2000).abs() <= 1);
        let mut same = vec![1234i16; 4];
        boost(&mut same, 0.0); // unset = 100%
        assert_eq!(same[0], 1234);
        let mut loud = vec![30000i16, -30000];
        boost(&mut loud, 4.0); // would clip hard; stays inside full scale, sign kept
        assert!(loud[0] > 29000 && loud[0] <= 32767 && loud[1] < -29000);
    }

    #[test]
    fn level() {
        assert_eq!(level_db(&[0; 480]), -100.0);
        let full: Vec<i16> = (0..480).map(|i| if i % 2 == 0 { 32767 } else { -32767 }).collect();
        assert!(level_db(&full) > -0.1);
    }

    #[test]
    fn resample_44k_to_48k_keeps_length_and_shape() {
        let mut r = Resampler::new(44_100, 48_000, 1);
        let mut out = vec![];
        for _ in 0..10 {
            let block: Vec<f32> = vec![0.5; 441];
            r.process(&block, &mut out);
        }
        assert!((out.len() as i64 - 4800).abs() <= 2, "len {}", out.len());
        assert!(out.iter().skip(1).all(|v| (v - 0.5).abs() < 1e-6));
    }

    #[test]
    fn remap_channels() {
        let mut o = vec![];
        remap(&[1.0, 0.0, 0.5, 0.5], 2, 1, &mut o);
        assert_eq!(o, vec![0.5, 0.5]);
        o.clear();
        remap(&[0.25], 1, 2, &mut o);
        assert_eq!(o, vec![0.25, 0.25]);
    }

    #[test]
    fn mixer_sums_gains_and_deafens() {
        let mut m = Mixer::new(300);
        m.set_gain("b", 0.5);
        m.push("a", &[1000; FRAME * 2 * 4]);
        m.push("b", &[1000; FRAME * 2 * 4]);
        let mut out = [0i16; FRAME * 2];
        m.mix(&mut out);
        assert_eq!(out[0], 1500);
        m.deafened = true;
        m.mix(&mut out);
        assert_eq!(out[0], 0);
    }

    #[test]
    fn mixer_caps_buffer_and_waits_for_prefill() {
        let mut m = Mixer::new(100);
        m.push("a", &[1; FRAME * 2 * 50]);
        assert_eq!(m.buffered_ms("a"), 100);
        let mut m = Mixer::new(300);
        m.push("a", &[7; FRAME * 2]); // only 10 ms: below prefill
        let mut out = [0i16; FRAME * 2];
        m.mix(&mut out);
        assert_eq!(out[0], 0);
        m.push("a", &[7; FRAME * 2 * 3]);
        m.mix(&mut out);
        assert_eq!(out[0], 7);
    }
}

/// How the outgoing audio is gated.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum GateMode {
    /// Always send (push-to-talk held, or open mic).
    Open,
    /// Send nothing (muted, push-to-talk released).
    Closed,
    /// Voice activity: open when speech is detected, with look-ahead so word starts aren't cut.
    Vad { threshold_db: f32 },
}

/// Look-ahead voice gate. Frames go through a short delay line; the gate opens as soon as speech
/// shows up anywhere in the look-ahead window, so the delayed output starts before the word does.
/// Holds open after speech and fades in/out over one frame (no clicks, no flicker).
pub struct Gate {
    pub mode: GateMode,
    lookahead: usize,
    hold_frames: u32,
    delay: VecDeque<(Vec<i16>, bool)>,
    since_speech: u32,
    gain: f32,
    pub open: bool,
}

impl Gate {
    pub fn new(lookahead_ms: usize, hold_ms: usize) -> Self {
        Gate { mode: GateMode::Closed, lookahead: lookahead_ms / 10, hold_frames: (hold_ms / 10) as u32, delay: VecDeque::new(), since_speech: u32::MAX, gain: 0.0, open: false }
    }

    /// Feed one 10 ms frame; `speech` says whether this frame holds speech. Returns the frame to send.
    pub fn process(&mut self, frame: Vec<i16>, speech: bool) -> Vec<i16> {
        let (mut out, want) = match self.mode {
            GateMode::Open => {
                self.delay.clear();
                (frame, true)
            }
            GateMode::Closed => {
                self.delay.clear();
                self.since_speech = u32::MAX;
                (frame, false)
            }
            GateMode::Vad { .. } => {
                self.delay.push_back((frame, speech));
                if self.delay.iter().any(|(_, s)| *s) {
                    self.since_speech = 0;
                } else {
                    self.since_speech = self.since_speech.saturating_add(1);
                }
                let f = if self.delay.len() > self.lookahead { self.delay.pop_front().unwrap().0 } else { vec![0; self.delay[0].0.len()] };
                (f, self.since_speech <= self.hold_frames)
            }
        };
        self.open = want;
        let target = if want { 1.0 } else { 0.0 };
        let n = out.len().max(1) as f32;
        let start = self.gain;
        for (i, s) in out.iter_mut().enumerate() {
            let g = start + (target - start) * (i as f32 + 1.0) / n;
            *s = (*s as f32 * g) as i16;
        }
        self.gain = target;
        out
    }
}

#[cfg(test)]
mod gate_tests {
    use super::*;

    #[test]
    fn lookahead_keeps_the_word_start() {
        let mut g = Gate::new(60, 300);
        g.mode = GateMode::Vad { threshold_db: -50.0 };
        let mut sent = vec![];
        // 10 silent frames, then speech starting at frame 10 (each frame's samples = its index).
        for i in 0..30i16 {
            let speech = i >= 10;
            let out = g.process(vec![i * 100 + 1; 480], speech);
            sent.push(out);
        }
        // Output is delayed by 6 frames; the frame carrying input #10 (the word start) must be at full volume.
        let word_start = sent.iter().position(|f| f[479] == 10 * 100 + 1).expect("word start sent");
        assert_eq!(word_start, 16);
        assert_eq!(sent[word_start][0], 1001);
        // Silence well before the word stays closed.
        assert_eq!(sent[8][479], 0);
    }

    #[test]
    fn closed_and_open_modes() {
        let mut g = Gate::new(60, 300);
        g.mode = GateMode::Closed;
        assert!(g.process(vec![500; 480], true).iter().all(|&s| s == 0));
        g.mode = GateMode::Open;
        let f = g.process(vec![500; 480], false);
        assert!(f[479] == 500 && f[0] < 500); // fades in over the first frame
    }

    #[test]
    fn hold_then_close() {
        let mut g = Gate::new(0, 100);
        g.mode = GateMode::Vad { threshold_db: -50.0 };
        g.process(vec![1000; 480], true);
        for _ in 0..10 {
            g.process(vec![1000; 480], false);
            assert!(g.open);
        }
        g.process(vec![1000; 480], false);
        assert!(!g.open);
    }
}
