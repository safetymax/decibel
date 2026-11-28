//! Headless native screen share check against the Go relay (server/internal/voice/testrelay):
//! alice shares the test pattern from voice-core's ScreenShare, bob watches with ScreenWatch and
//! must receive frames of about the chosen size. Then alice stops and bob's stream ends.
//! Usage: cargo run --example share_check -- http://127.0.0.1:7801
use decibel_voice_core::screen::ScreenWatch;
use decibel_voice_core::share::{ScreenShare, ShareQuality, ShareSource};
use decibel_voice_core::{Engine, Options, Output};
use std::sync::atomic::{AtomicU32, AtomicU64, Ordering};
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

#[tokio::main]
async fn main() {
    let base = std::env::args().nth(1).unwrap_or_else(|| "http://127.0.0.1:7801".into());
    let _va = voice(&base, "alice").await;
    let _vb = voice(&base, "bob").await;

    // Alice shares the test pattern at 720p30.
    let offer = bpost(format!("{base}/screen/start?token=alice&q=720p30"), String::new()).await;
    let q = ShareQuality { width: 1280, height: 720, fps: 30, kbps: 2500 };
    let (share, ans) = ScreenShare::start(ShareSource::TestPattern, q, offer, None, Arc::new(|why| eprintln!("share ended: {why}"))).await.expect("share");
    bpost(format!("{base}/screen/answer?token=alice&kind=pub"), ans).await;

    // Bob watches.
    let streams: Arc<std::sync::Mutex<Vec<(String, bool)>>> = Default::default();
    let s2 = streams.clone();
    let watch = ScreenWatch::new(Arc::new(move |tok, on| s2.lock().unwrap().push((tok, on))));
    bpost(format!("{base}/screen/watch?token=bob&sharer=alice"), String::new()).await;
    let frames = Arc::new(AtomicU64::new(0));
    let size = Arc::new(AtomicU32::new(0));
    let mut viewing = false;
    for _ in 0..80 {
        let url = format!("{base}/screen/offer?token=bob");
        let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap()).await.unwrap();
        if r.status() == 200 {
            let ans = watch.answer(r.into_string().unwrap()).await.unwrap();
            bpost(format!("{base}/screen/answer?token=bob&kind=sub"), ans).await;
        }
        if !viewing && !watch.streams().is_empty() {
            viewing = true;
            let (f, sz, w2) = (frames.clone(), size.clone(), watch.clone());
            let tok = watch.streams()[0].clone();
            watch.view(&tok, 1280, 720, Arc::new(move |jpeg: Vec<u8>| {
                f.fetch_add(1, Ordering::Relaxed);
                sz.store(u16::from_le_bytes([jpeg[0], jpeg[1]]) as u32, Ordering::Relaxed);
                w2.ack("alice");
            }));
        }
        if frames.load(Ordering::Relaxed) > 30 {
            break;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    let got = frames.load(Ordering::Relaxed);
    let width = size.load(Ordering::Relaxed);
    let sent = share.stats();
    let recv = watch.stats("alice");
    println!("alice sends {sent:?}; bob got {got} frames, width {width}, {recv:?}");

    share.stop();
    bpost(format!("{base}/screen/stop?token=alice"), String::new()).await;
    let mut ended = false;
    for _ in 0..50 {
        // The relay closes bob's watch connection (his only stream ended): voice.screen.closed.
        let url = format!("{base}/screen/closed?token=bob");
        let n = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap().into_string().unwrap()).await.unwrap();
        if n.trim() != "0" || streams.lock().unwrap().iter().any(|(t, on)| t == "alice" && !on) {
            ended = true;
            break;
        }
        // The relay renegotiates the watch connection when the share ends.
        let url = format!("{base}/screen/offer?token=bob");
        let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap()).await.unwrap();
        if r.status() == 200 {
            let ans = watch.answer(r.into_string().unwrap()).await.unwrap();
            bpost(format!("{base}/screen/answer?token=bob&kind=sub"), ans).await;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    println!("stream ended for bob after stop: {ended}");
    let ok = got > 30 && width >= 640 && sent.frames > 30 && ended;
    println!("{}", if ok { "NATIVE SHARE OK" } else { "NATIVE SHARE FAILED" });
    watch.close();
    std::process::exit(if ok { 0 } else { 1 });
}
