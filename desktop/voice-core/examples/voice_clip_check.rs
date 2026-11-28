//! Headless voice clip check against the Go relay: alice and bob send test tones; carol keeps voice
//! clips. Allowed = alice only -> the clip has sound; allowed = nobody -> the clip is silent.
//! Usage: EXAMPLE=voice_clip_check tools/e2e/voice-native.sh
use decibel_voice_core::{Engine, Options, Output};
use std::sync::Arc;
use std::time::Duration;

fn post(url: &str, body: &str) -> String {
    ureq::post(url).send_string(body).expect("relay").into_string().unwrap()
}
async fn bpost(url: String, body: String) -> String {
    tokio::task::spawn_blocking(move || post(&url, &body)).await.unwrap()
}
async fn join(base: &str, token: &str, tone: bool) -> Engine {
    let e = Engine::new(Options { test_tone: tone, ..Default::default() }, Arc::new(|_| {}), Output::Null).unwrap();
    let offer = bpost(format!("{base}/join?token={token}&ch=1"), String::new()).await;
    let ans = e.answer(offer).await.unwrap();
    bpost(format!("{base}/answer?token={token}"), ans).await;
    e.set_transmit(tone);
    e
}
/// Keeps answering renegotiation offers for a while (the relay sends them when others join).
async fn pump(base: &str, who: &[(&str, &Engine)], secs: u64) {
    let end = std::time::Instant::now() + Duration::from_secs(secs);
    while std::time::Instant::now() < end {
        for (tok, e) in who {
            let url = format!("{base}/offer?token={tok}");
            let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().ok()).await.unwrap();
            if let Some(r) = r {
                if r.status() == 200 {
                    let ans = e.answer(r.into_string().unwrap()).await.unwrap();
                    bpost(format!("{base}/answer?token={tok}"), ans).await;
                }
            }
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
}
fn peak(wav: &[u8]) -> i32 {
    wav.get(44..).unwrap_or(&[]).chunks_exact(2).map(|b| (i16::from_le_bytes([b[0], b[1]]) as i32).abs()).max().unwrap_or(0)
}

#[tokio::main]
async fn main() {
    let base = std::env::args().nth(1).unwrap_or_else(|| "http://127.0.0.1:7801".into());
    let a = join(&base, "alice", true).await;
    let b = join(&base, "bob", true).await;
    let c = join(&base, "carol", false).await;
    pump(&base, &[("alice", &a), ("bob", &b), ("carol", &c)], 3).await;
    let empty = c.clip_wav();
    c.clip_keep(Some(30));
    c.clip_allow(vec!["alice".into()]);
    pump(&base, &[("alice", &a), ("bob", &b), ("carol", &c)], 3).await;
    let with_alice = c.clip_wav();
    c.clip_keep(None);
    c.clip_keep(Some(30));
    c.clip_allow(vec![]);
    pump(&base, &[("alice", &a), ("bob", &b), ("carol", &c)], 2).await;
    let nobody = c.clip_wav();
    // my own voice is in my clip only when I allow it
    a.clip_keep(Some(30));
    a.clip_allow(vec!["@self".into()]);
    pump(&base, &[("alice", &a), ("bob", &b), ("carol", &c)], 2).await;
    let own = a.clip_wav();
    println!("not keeping: {} bytes; alice allowed: {} bytes peak {}; nobody allowed: {} bytes peak {}", empty.len(), with_alice.len(), peak(&with_alice), nobody.len(), peak(&nobody));
    println!("alice's own voice in her clip: peak {}", peak(&own));
    let ok = peak(&own) > 2000 && empty.is_empty() && with_alice.len() > 44 + 48000 * 4 && peak(&with_alice) > 2000 && nobody.len() > 44 && peak(&nobody) == 0;
    println!("{}", if ok { "VOICE CLIPS OK" } else { "VOICE CLIPS FAILED" });
    std::process::exit(if ok { 0 } else { 1 });
}
