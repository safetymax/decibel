//! Headless native voice check for real-life call patterns (Max 2026-11-24: "sometimes we don't hear
//! each other, sometimes only one way"): leave + rejoin, reconnect without leaving (replaced), and a
//! third person joining. Every step checks who receives audio from whom.
//! Usage: cargo run --example relay_cycles -- http://127.0.0.1:7801
use decibel_voice_core::{Engine, Event, Options, Output};
use std::collections::HashMap;
use std::sync::Arc;
use std::time::Duration;

fn post(url: &str, body: &str) -> String {
    ureq::post(url).send_string(body).expect("relay").into_string().unwrap()
}

async fn join(base: &str, token: &str) -> Engine {
    let opts = Options { test_tone: true, bitrate_kbps: 64, ..Default::default() };
    let tok = token.to_string();
    let e = Engine::new(opts, Arc::new(move |ev| if let Event::Failed(w) = ev { eprintln!("{tok}: failed: {w}") }), Output::Null).unwrap();
    let (b, t) = (base.to_string(), token.to_string());
    let offer = tokio::task::spawn_blocking(move || post(&format!("{b}/join?token={t}&ch=1"), "")).await.unwrap();
    let ans = e.answer(offer).await.unwrap();
    let (b, t) = (base.to_string(), token.to_string());
    tokio::task::spawn_blocking(move || post(&format!("{b}/answer?token={t}"), &ans)).await.unwrap();
    e.set_transmit(true);
    e
}

async fn pump(base: &str, ps: &HashMap<&str, Engine>, ms: u64) {
    for _ in 0..ms / 100 {
        for (t, e) in ps {
            let url = format!("{base}/offer?token={t}");
            let r = tokio::task::spawn_blocking(move || ureq::get(&url).call().unwrap()).await.unwrap();
            if r.status() == 200 {
                let offer = r.into_string().unwrap();
                match e.answer(offer).await {
                    Ok(ans) => {
                        let (b, t) = (base.to_string(), t.to_string());
                        tokio::task::spawn_blocking(move || post(&format!("{b}/answer?token={t}"), &ans)).await.unwrap();
                    }
                    Err(err) => eprintln!("{t}: answer failed: {err}"),
                }
            }
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
}

/// Every pair must receive new audio during `ms`.
async fn check(step: &str, base: &str, ps: &HashMap<&str, Engine>, fails: &mut Vec<String>) {
    let before: HashMap<(String, String), u64> = ps.iter().flat_map(|(a, e)| ps.keys().filter(move |b| *b != a).map(move |b| ((a.to_string(), b.to_string()), e.received(b)))).collect();
    pump(base, ps, 2500).await;
    let mut line = vec![];
    for ((a, b), n0) in &before {
        let n = ps[a.as_str()].received(b) - n0;
        line.push(format!("{a}<-{b}:{}", n / 960));
        if n < 960 * 20 {
            fails.push(format!("{step}: {a} doesn't hear {b} ({} frames)", n / 960));
        }
    }
    line.sort();
    println!("{step:<28} {}", line.join(" "));
}

#[tokio::main]
async fn main() {
    let base = std::env::args().nth(1).unwrap_or_else(|| "http://127.0.0.1:7801".into());
    let mut fails = vec![];
    let mut ps: HashMap<&str, Engine> = HashMap::new();
    ps.insert("alice", join(&base, "alice").await);
    ps.insert("bob", join(&base, "bob").await);
    check("start", &base, &ps, &mut fails).await;
    for i in 0..3 {
        // Bob leaves properly and joins again with a fresh engine.
        ps.remove("bob").unwrap().close();
        let b = base.clone();
        tokio::task::spawn_blocking(move || post(&format!("{b}/leave?token=bob"), "")).await.unwrap();
        pump(&base, &ps, 600).await;
        ps.insert("bob", join(&base, "bob").await);
        check(&format!("bob rejoined #{}", i + 1), &base, &ps, &mut fails).await;
    }
    for i in 0..3 {
        // Alice reconnects without leaving (network drop: the server replaces her old peer).
        ps.remove("alice").unwrap().close();
        ps.insert("alice", join(&base, "alice").await);
        check(&format!("alice replaced #{}", i + 1), &base, &ps, &mut fails).await;
    }
    ps.insert("carol", join(&base, "carol").await);
    check("carol joined", &base, &ps, &mut fails).await;
    ps.remove("bob").unwrap().close();
    let b = base.clone();
    tokio::task::spawn_blocking(move || post(&format!("{b}/leave?token=bob"), "")).await.unwrap();
    check("bob left (3 -> 2)", &base, &ps, &mut fails).await;
    ps.insert("bob", join(&base, "bob").await);
    check("bob back (3 people)", &base, &ps, &mut fails).await;
    for e in ps.values() {
        e.close();
    }
    if fails.is_empty() {
        println!("VOICE CYCLES OK");
    } else {
        println!("VOICE CYCLES FAILED\n{}", fails.join("\n"));
    }
    std::process::exit(if fails.is_empty() { 0 } else { 1 });
}
