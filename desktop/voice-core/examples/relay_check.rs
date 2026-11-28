//! Headless native voice check against the Go relay (server/internal/voice/testrelay):
//! two engines send test tones and must hear each other. No audio devices, no GUI.
//! Usage: cargo run --example relay_check -- http://127.0.0.1:7801
use decibel_voice_core::{Engine, Event, Options, Output};
use std::sync::Arc;
use std::time::Duration;

fn post(url: &str, body: &str) -> String {
    ureq::post(url).send_string(body).expect("relay").into_string().unwrap()
}

async fn client(base: &str, token: &str) -> Engine {
    // Processing off: noise suppression treats a steady test tone as noise and removes it.
    let opts = Options { test_tone: true, bitrate_kbps: 64, ..Default::default() };
    let tok = token.to_string();
    let e = Engine::new(opts, Arc::new(move |ev| if let Event::Failed(w) = ev { eprintln!("{tok}: failed: {w}") }), Output::Null).unwrap();
    let b = base.to_string();
    let t = token.to_string();
    let offer = tokio::task::spawn_blocking(move || post(&format!("{b}/join?token={t}&ch=1"), "")).await.unwrap();
    let ans = e.answer(offer).await.unwrap();
    let b = base.to_string();
    let t = token.to_string();
    tokio::task::spawn_blocking(move || post(&format!("{b}/answer?token={t}"), &ans)).await.unwrap();
    e.set_transmit(true);
    e
}

async fn pump(base: &str, token: &str, e: &Engine) {
    let url = format!("{base}/offer?token={token}");
    let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap()).await.unwrap();
    if r.status() == 200 {
        let offer = r.into_string().unwrap();
        let ans = e.answer(offer).await.unwrap();
        let b = base.to_string();
        let t = token.to_string();
        tokio::task::spawn_blocking(move || post(&format!("{b}/answer?token={t}"), &ans)).await.unwrap();
    }
}

#[tokio::main]
async fn main() {
    let base = std::env::args().nth(1).unwrap_or_else(|| "http://127.0.0.1:7801".into());
    let a = client(&base, "alice").await;
    let b = client(&base, "bob").await;
    for _ in 0..40 {
        pump(&base, "alice", &a).await;
        pump(&base, "bob", &b).await;
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    let (sa, sb) = (a.stats().await, b.stats().await);
    let (la, lb) = (a.output_level(), b.output_level());
    println!("alice: {:?} hears {la:.1} dBFS ({} {})", sa, a.connection_state(), a.buffered_ms("bob"));
    println!("bob:   {:?} hears {lb:.1} dBFS ({})", sb, b.connection_state());
    // Mute bob: alice's output must go quiet.
    b.set_transmit(false);
    tokio::time::sleep(Duration::from_millis(1500)).await;
    let quiet = a.output_level();
    println!("alice after bob muted: {quiet:.1} dBFS");
    let ok = la > -40.0 && lb > -40.0 && quiet < -60.0;
    println!("{}", if ok { "NATIVE VOICE OK" } else { "NATIVE VOICE FAILED" });
    a.close();
    b.close();
    std::process::exit(if ok { 0 } else { 1 });
}
