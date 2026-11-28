//! A native engine listens to a bot (server/botkit/voice/relaybot) through the Go test relay and must
//! hear it. Usage: run testrelay, start this, then relaybot:
//!   cargo run --example bot_listen -- http://127.0.0.1:7801
use decibel_voice_core::{Engine, Event, Options, Output};
use std::sync::Arc;
use std::time::Duration;

fn post(url: &str, body: &str) -> String {
    ureq::post(url).send_string(body).expect("relay").into_string().unwrap()
}

#[tokio::main]
async fn main() {
    let base = std::env::args().nth(1).unwrap_or_else(|| "http://127.0.0.1:7801".into());
    let opts = Options { test_tone: false, bitrate_kbps: 64, ..Default::default() };
    let e = Engine::new(opts, Arc::new(|ev| if let Event::Failed(w) = ev { eprintln!("failed: {w}") }), Output::Null).unwrap();
    let b = base.clone();
    let offer = tokio::task::spawn_blocking(move || post(&format!("{b}/join?token=max&ch=1"), "")).await.unwrap();
    let ans = e.answer(offer).await.unwrap();
    let b = base.clone();
    tokio::task::spawn_blocking(move || post(&format!("{b}/answer?token=max"), &ans)).await.unwrap();
    let mut best = -100.0f32;
    for _ in 0..150 {
        let url = format!("{base}/offer?token=max");
        let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap()).await.unwrap();
        if r.status() == 200 {
            let offer = r.into_string().unwrap();
            let ans = e.answer(offer).await.unwrap();
            let b = base.clone();
            tokio::task::spawn_blocking(move || post(&format!("{b}/answer?token=max"), &ans)).await.unwrap();
        }
        best = best.max(e.output_level());
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    println!("received from bot: {} samples, loudest output {best:.1} dBFS, buffered {} ms", e.received("bot"), e.buffered_ms("bot"));
    let ok = best > -40.0;
    println!("{}", if ok { "BOT AUDIO OK" } else { "BOT AUDIO SILENT" });
    e.close();
    std::process::exit(if ok { 0 } else { 1 });
}
