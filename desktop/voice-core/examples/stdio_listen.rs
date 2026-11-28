//! A native voice engine driven over stdin/stdout (JSON lines), for end-to-end checks with real servers:
//! a script does the signaling (tools/live/botlisten.mjs), this does the audio exactly like the app.
//!   in:  {"offer": "<sdp>"}            out: {"answer": "<sdp>"}
//!   out every 500 ms: {"level": dBFS, "recv": {token: samples}, "state": "..."}
use decibel_voice_core::{Engine, Event, Options, Output};
use std::io::BufRead;
use std::sync::Arc;
use std::time::Duration;

#[tokio::main]
async fn main() {
    let opts = Options { test_tone: false, bitrate_kbps: 64, ..Default::default() };
    let e = Arc::new(Engine::new(opts, Arc::new(|ev| if let Event::Failed(w) = ev { eprintln!("failed: {w}") }), Output::Null).unwrap());
    let (tx, mut rx) = tokio::sync::mpsc::unbounded_channel::<String>();
    std::thread::spawn(move || {
        for line in std::io::stdin().lock().lines().map_while(Result::ok) {
            if tx.send(line).is_err() {
                break;
            }
        }
    });
    let e2 = e.clone();
    tokio::spawn(async move {
        loop {
            tokio::time::sleep(Duration::from_millis(500)).await;
            let watch = std::env::var("WATCH").unwrap_or_default();
            println!("{}", serde_json::json!({ "level": e2.output_level(), "recv": e2.received(&watch), "buffered": e2.buffered_ms(&watch), "state": e2.connection_state() }));
        }
    });
    while let Some(line) = rx.recv().await {
        let v: serde_json::Value = match serde_json::from_str(&line) { Ok(v) => v, Err(_) => continue };
        if let Some(o) = v["offer"].as_str() {
            match e.answer(o.to_string()).await {
                Ok(a) => println!("{}", serde_json::json!({ "answer": a })),
                Err(err) => println!("{}", serde_json::json!({ "error": err })),
            }
        }
    }
}
