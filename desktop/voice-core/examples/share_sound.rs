//! Headless check of screen share SOUND in the Linux app (PipeWire), against the Go relay:
//! a tone plays into a temporary silent sink (nothing audible), alice shares the test pattern with
//! that app's sound (pw-play), bob watches with sound and must hear the tone through on_audio.
//! Usage: EXAMPLE=share_sound tools/e2e/voice-native.sh   (needs PipeWire + pactl)
use decibel_voice_core::appaudio;
use decibel_voice_core::screen::ScreenWatch;
use decibel_voice_core::share::{ScreenShare, ShareQuality, ShareSource};
use decibel_voice_core::{Engine, Options, Output};
use std::process::Command;
use std::sync::atomic::{AtomicI32, AtomicU64, Ordering};
use std::sync::Arc;
use std::time::Duration;

fn post(url: &str, body: &str) -> String {
    ureq::post(url).send_string(body).expect("relay").into_string().unwrap()
}
async fn bpost(url: String, body: String) -> String {
    tokio::task::spawn_blocking(move || post(&url, &body)).await.unwrap()
}
async fn voice(base: &str, token: &str) -> Engine {
    let e = Engine::new(Options { test_tone: true, ..Default::default() }, Arc::new(|_| {}), Output::Null).unwrap();
    let offer = bpost(format!("{base}/join?token={token}&ch=1"), String::new()).await;
    let ans = e.answer(offer).await.unwrap();
    bpost(format!("{base}/answer?token={token}"), ans).await;
    e
}

fn tone_wav() -> std::path::PathBuf {
    let p = std::env::temp_dir().join("decibel-share-sound-tone.wav");
    let n = 48000 * 20;
    let mut b = Vec::with_capacity(44 + n * 4);
    b.extend_from_slice(b"RIFF");
    b.extend_from_slice(&((36 + n * 4) as u32).to_le_bytes());
    b.extend_from_slice(b"WAVEfmt ");
    for v in [16u32.to_le_bytes().to_vec(), 1u16.to_le_bytes().to_vec(), 2u16.to_le_bytes().to_vec(), 48000u32.to_le_bytes().to_vec(), (48000u32 * 4).to_le_bytes().to_vec(), 4u16.to_le_bytes().to_vec(), 16u16.to_le_bytes().to_vec()] {
        b.extend_from_slice(&v);
    }
    b.extend_from_slice(b"data");
    b.extend_from_slice(&((n * 4) as u32).to_le_bytes());
    for i in 0..n {
        let v = ((i as f32 * 2.0 * std::f32::consts::PI * 440.0 / 48000.0).sin() * 9000.0) as i16;
        b.extend_from_slice(&v.to_le_bytes());
        b.extend_from_slice(&v.to_le_bytes());
    }
    std::fs::write(&p, b).unwrap();
    p
}

#[tokio::main]
async fn main() {
    let base = std::env::args().nth(1).unwrap_or_else(|| "http://127.0.0.1:7801".into());
    assert!(appaudio::available(), "needs pw-record + pw-dump");
    let m = Command::new("pactl").args(["load-module", "module-null-sink", "sink_name=decibel_share_null"]).output().unwrap();
    let module = String::from_utf8_lossy(&m.stdout).trim().to_string();
    let mut play = Command::new("pw-play").args(["--target", "decibel_share_null"]).arg(tone_wav()).spawn().unwrap();
    let cleanup = move |play: &mut std::process::Child| {
        let _ = play.kill();
        let _ = Command::new("pactl").args(["unload-module", &module]).status();
    };
    tokio::time::sleep(Duration::from_millis(700)).await;
    let apps = appaudio::apps();
    println!("apps playing sound: {:?}", apps.iter().map(|a| &a.name).collect::<Vec<_>>());

    let _va = voice(&base, "alice").await;
    let _vb = voice(&base, "bob").await;
    let offer = bpost(format!("{base}/screen/start?token=alice&q=720p30&audio=1"), String::new()).await;
    let q = ShareQuality { width: 1280, height: 720, fps: 30, kbps: 2500 };
    let (share, ans) = ScreenShare::start(ShareSource::TestPattern, q, offer, Some("pw-play".into()), Arc::new(|why| eprintln!("share ended: {why}"))).await.expect("share");
    bpost(format!("{base}/screen/answer?token=alice&kind=pub"), ans).await;

    let watch = ScreenWatch::new(Arc::new(|_, _| {}));
    let (samples, peak, ended) = (Arc::new(AtomicU64::new(0)), Arc::new(AtomicI32::new(0)), Arc::new(AtomicU64::new(0)));
    {
        let (s, p, e) = (samples.clone(), peak.clone(), ended.clone());
        watch.set_on_audio(Arc::new(move |tok, d| {
            assert_eq!(tok, "alice");
            match d {
                Some(d) => {
                    s.fetch_add(d.len() as u64, Ordering::Relaxed);
                    let m = d.iter().map(|x| (*x as i32).abs()).max().unwrap_or(0);
                    p.fetch_max(m, Ordering::Relaxed);
                }
                None => {
                    e.fetch_add(1, Ordering::Relaxed);
                }
            }
        }));
    }
    bpost(format!("{base}/screen/watch?token=bob&sharer=alice&audio=1"), String::new()).await;
    for _ in 0..80 {
        let url = format!("{base}/screen/offer?token=bob");
        let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap()).await.unwrap();
        if r.status() == 200 {
            let ans = watch.answer(r.into_string().unwrap()).await.unwrap();
            bpost(format!("{base}/screen/answer?token=bob&kind=sub"), ans).await;
        }
        if samples.load(Ordering::Relaxed) > 48000 * 2 * 3 && peak.load(Ordering::Relaxed) > 3000 {
            break;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    let (got, pk) = (samples.load(Ordering::Relaxed), peak.load(Ordering::Relaxed));
    println!("bob heard {} ms of share sound, peak {pk}", got / 96);
    share.stop();
    watch.close();
    cleanup(&mut play);
    let ok = got > 48000 * 2 * 3 && pk > 3000 && ended.load(Ordering::Relaxed) >= 1;
    println!("{}", if ok { "PASS share sound" } else { "FAIL share sound" });
    std::process::exit(if ok { 0 } else { 1 });
}
