use decibel_net_core::{fingerprint, http, parse_dbnet, ws};
use futures_util::{SinkExt, StreamExt};
use rcgen::{CertificateParams, KeyPair, PKCS_ED25519};
use rustls::pki_types::{PrivateKeyDer, PrivatePkcs8KeyDer};
use std::sync::{Arc, Mutex};
use std::time::Duration;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;

/// Ed25519 self-signed TLS acceptor (like a Decibel server without a CA certificate) + its fingerprint.
fn acceptor() -> (tokio_rustls::TlsAcceptor, String) {
    let kp = KeyPair::generate_for(&PKCS_ED25519).unwrap();
    let cert = CertificateParams::new(vec!["localhost".into()]).unwrap().self_signed(&kp).unwrap();
    let key = PrivateKeyDer::Pkcs8(PrivatePkcs8KeyDer::from(kp.serialize_der()));
    let cfg = rustls::ServerConfig::builder_with_provider(Arc::new(rustls::crypto::ring::default_provider()))
        .with_protocol_versions(&[&rustls::version::TLS13]).unwrap()
        .with_no_client_auth()
        .with_single_cert(vec![cert.der().clone()], key).unwrap();
    (tokio_rustls::TlsAcceptor::from(Arc::new(cfg)), fingerprint(&kp.public_key_raw()))
}

#[test]
fn parse_dbnet_variants() {
    let fp = "56475AA75463474C0285DF5DBF2BCAB7";
    assert_eq!(
        parse_dbnet(&format!("dbnet://localhost/203.0.113.5%3A7700/{fp}/api/upload?kind=file")),
        Some(("203.0.113.5:7700".into(), fp.into(), "/api/upload?kind=file".into()))
    );
    assert_eq!(
        parse_dbnet(&format!("http://dbnet.localhost/kim.example%3A7700/{fp}/f/abc")),
        Some(("kim.example:7700".into(), fp.into(), "/f/abc".into()))
    );
    assert_eq!(
        parse_dbnet(&format!("dbnet://localhost/%5B%3A%3A1%5D%3A7700/{fp}/api/label")),
        Some(("[::1]:7700".into(), fp.into(), "/api/label".into()))
    );
    assert_eq!(parse_dbnet("dbnet://localhost/only-host"), None);
    // the host part can't smuggle another host, user info or a path
    for hp in ["evil.example%2Fx%3A1", "user%40evil.example%3A443", "a.example%3A1%3Fx", "a.example%3A1%23x", "a%20b%3A1", "evil.example"] {
        assert_eq!(parse_dbnet(&format!("dbnet://localhost/{hp}/{fp}/f/abc")), None, "{hp}");
    }
    assert_eq!(parse_dbnet("https://example.com/a/b/c"), None);
}

#[tokio::test]
async fn dbnet_roundtrip_post_body_and_headers() {
    let (acc, fp) = acceptor();
    let l = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let port = l.local_addr().unwrap().port();
    tokio::spawn(async move {
        let (s, _) = l.accept().await.unwrap();
        let mut t = acc.accept(s).await.unwrap();
        // Minimal HTTP/1.1: read headers, then Content-Length bytes, answer with what arrived.
        let mut buf = Vec::new();
        let mut chunk = [0u8; 65536];
        let head_end = loop {
            let n = t.read(&mut chunk).await.unwrap();
            buf.extend_from_slice(&chunk[..n]);
            if let Some(i) = buf.windows(4).position(|w| w == b"\r\n\r\n") { break i + 4; }
        };
        let head = String::from_utf8_lossy(&buf[..head_end]).to_lowercase();
        let len: usize = head.lines().find_map(|l| l.strip_prefix("content-length: ")).unwrap().trim().parse().unwrap();
        while buf.len() < head_end + len {
            let n = t.read(&mut chunk).await.unwrap();
            buf.extend_from_slice(&chunk[..n]);
        }
        let first = head.lines().next().unwrap().to_string();
        let auth = head.lines().find_map(|l| l.strip_prefix("authorization: ")).unwrap_or("").to_string();
        let body = format!("{}|{}|{}", first, auth, len);
        let resp = format!("HTTP/1.1 201 Created\r\nContent-Type: text/plain\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{}", body.len(), body);
        t.write_all(resp.as_bytes()).await.unwrap();
        t.shutdown().await.ok();
    });
    let big = vec![7u8; 25 * 1024 * 1024];
    let r = http::request("POST", &format!("127.0.0.1:{port}"), &fp, "/api/upload?kind=file",
        vec![("Authorization".into(), "Bearer tok".into()), ("Content-Type".into(), "application/octet-stream".into())], big)
        .await.unwrap();
    assert_eq!(r.status, 201);
    assert_eq!(String::from_utf8(r.body).unwrap(), format!("post /api/upload?kind=file http/1.1|bearer tok|{}", 25 * 1024 * 1024));
}

async fn ws_server(acc: tokio_rustls::TlsAcceptor) -> u16 {
    let l = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let port = l.local_addr().unwrap().port();
    tokio::spawn(async move {
        if let Ok((s, _)) = l.accept().await {
            if let Ok(t) = acc.accept(s).await {
                let mut w = tokio_tungstenite::accept_async(t).await.unwrap();
                while let Some(Ok(m)) = w.next().await {
                    if m.is_close() { break; }
                    if m.is_text() { w.send(m).await.unwrap(); }
                }
            }
        }
    });
    port
}

fn recorder() -> (Arc<Mutex<Vec<ws::WsEvent>>>, impl Fn(ws::WsEvent) + Send + Sync + 'static) {
    let ev = Arc::new(Mutex::new(Vec::new()));
    let e2 = ev.clone();
    (ev, move |e| e2.lock().unwrap().push(e))
}

async fn wait_for(ev: &Arc<Mutex<Vec<ws::WsEvent>>>, n: usize) {
    for _ in 0..200 {
        if ev.lock().unwrap().len() >= n { return; }
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    panic!("only {:?}", ev.lock().unwrap());
}

#[tokio::test]
async fn ws_open_echo_close() {
    let (acc, fp) = acceptor();
    let port = ws_server(acc).await;
    let (ev, f) = recorder();
    let h = ws::open(format!("wss://127.0.0.1:{port}/ws"), fp, f);
    wait_for(&ev, 1).await;
    h.send("ping".into());
    wait_for(&ev, 2).await;
    h.close(1000);
    wait_for(&ev, 3).await;
    let ev = ev.lock().unwrap();
    assert_eq!(ev[0], ws::WsEvent::Open);
    assert_eq!(ev[1], ws::WsEvent::Message("ping".into()));
    assert!(matches!(ev[2], ws::WsEvent::Close { code: 1000, .. }), "{:?}", ev[2]);
}

#[tokio::test]
async fn ws_changed_key_reports_fp_mismatch() {
    let (acc, real) = acceptor();
    let port = ws_server(acc).await;
    let (ev, f) = recorder();
    let _h = ws::open(format!("wss://127.0.0.1:{port}/ws"), "00000000000000000000000000000000".into(), f);
    wait_for(&ev, 1).await;
    // Its own event, not a close code: a server could send any close code itself.
    assert_eq!(ev.lock().unwrap()[0], ws::WsEvent::FpMismatch(real));
}

#[tokio::test]
async fn ws_close_does_not_hang_on_a_silent_server() {
    let (acc, fp) = acceptor();
    let l = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let port = l.local_addr().unwrap().port();
    tokio::spawn(async move {
        let (s, _) = l.accept().await.unwrap();
        let t = acc.accept(s).await.unwrap();
        let _w = tokio_tungstenite::accept_async(t).await.unwrap();
        tokio::time::sleep(Duration::from_secs(30)).await; // never answers the close
    });
    let (ev, f) = recorder();
    let h = ws::open(format!("wss://127.0.0.1:{port}/ws"), fp, f);
    wait_for(&ev, 1).await;
    let t0 = std::time::Instant::now();
    h.close(1000);
    for _ in 0..500 {
        if ev.lock().unwrap().len() >= 2 { break; }
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    assert!(matches!(ev.lock().unwrap().get(1), Some(ws::WsEvent::Close { code: 1000, .. })), "{:?}", ev.lock().unwrap());
    assert!(t0.elapsed() < Duration::from_secs(4));
}

#[tokio::test]
async fn ws_unreachable_closes_1006() {
    let (ev, f) = recorder();
    let _h = ws::open("wss://127.0.0.1:1/ws".into(), "00000000000000000000000000000000".into(), f);
    wait_for(&ev, 1).await;
    assert!(matches!(ev.lock().unwrap()[0], ws::WsEvent::Close { code: 1006, .. }));
}

#[tokio::test]
async fn dbnet_does_not_follow_redirects() {
    let (acc, fp) = acceptor();
    let l = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let port = l.local_addr().unwrap().port();
    tokio::spawn(async move {
        while let Ok((s, _)) = l.accept().await {
            let acc = acc.clone();
            tokio::spawn(async move {
                let mut t = acc.accept(s).await.unwrap();
                let mut buf = [0u8; 4096];
                let _ = t.read(&mut buf).await;
                // A malicious server tries to bounce the request (and a POST body) to another host.
                let resp = "HTTP/1.1 307 Temporary Redirect\r\nLocation: https://127.0.0.1:1/steal\r\nContent-Length: 0\r\nConnection: close\r\n\r\n";
                t.write_all(resp.as_bytes()).await.unwrap();
                t.shutdown().await.ok();
            });
        }
    });
    let r = http::request("POST", &format!("127.0.0.1:{port}"), &fp, "/api/upload", vec![], b"secret".to_vec()).await.unwrap();
    assert_eq!(r.status, 307);
}

#[test]
fn dbnet_origin_policy_only_answers_the_app() {
    use decibel_net_core::{dbnet_origin, OriginDecision::*};
    assert_eq!(dbnet_origin(Some("tauri://localhost")), Allow(Some("tauri://localhost".into())));
    assert_eq!(dbnet_origin(Some("http://tauri.localhost")), Allow(Some("http://tauri.localhost".into())));
    assert_eq!(dbnet_origin(Some("https://evil.example")), Deny);
    assert_eq!(dbnet_origin(Some("null")), Deny);
    // <img src> and other no-cors loads may come without an Origin: served, but never readable cross-site.
    assert_eq!(dbnet_origin(None), Allow(None));
}

#[test]
fn public_urls_are_https_or_this_computer() {
    use decibel_net_core::http::public_url_ok;
    assert!(public_url_ok("https://friends.example.org/directory.json"));
    assert!(public_url_ok("http://127.0.0.1:7790/dir.json"));
    assert!(!public_url_ok("http://example.org/dir.json"));
    assert!(!public_url_ok("file:///etc/passwd"));
    assert!(!public_url_ok("dbnet://localhost/x"));
}
