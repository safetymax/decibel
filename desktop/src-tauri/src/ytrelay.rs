//! YouTube in the desktop app: the webview's own address (tauri://localhost, http://tauri.localhost) can't
//! give YouTube the Referer its player now requires ("Error 153"). So the app serves one static page on
//! 127.0.0.1 (random port) that embeds the youtube-nocookie player and passes the player's postMessage
//! protocol between it and the app. Nothing else is served; the page holds no data.
use std::io::{Read, Write};
use std::net::TcpListener;
use std::sync::OnceLock;

const PAGE: &str = r#"<!doctype html><html><head><meta charset="utf-8"><meta name="referrer" content="strict-origin-when-cross-origin">
<style>html,body{margin:0;height:100%;background:#000;overflow:hidden}iframe{border:0;width:100%;height:100%;display:block}</style></head>
<body><iframe id="f" allow="autoplay; encrypted-media; picture-in-picture; fullscreen" allowfullscreen referrerpolicy="strict-origin-when-cross-origin"></iframe>
<script>
const YT = 'https://www.youtube-nocookie.com', q = new URLSearchParams(location.search), v = q.get('v') || '', f = document.getElementById('f')
if (/^[A-Za-z0-9_-]{11}$/.test(v)) {
  const p = new URLSearchParams({ enablejsapi: '1', rel: '0', modestbranding: '1', playsinline: '1', origin: location.origin })
  const s = parseInt(q.get('start') || '0', 10); if (s > 0) p.set('start', String(s))
  if (q.get('autoplay') === '1') p.set('autoplay', '1')
  f.src = YT + '/embed/' + v + '?' + p
}
addEventListener('message', (e) => {
  if (e.source === parent && typeof e.data === 'string') f.contentWindow && f.contentWindow.postMessage(e.data, YT)
  else if (e.source === f.contentWindow && e.origin === YT) parent.postMessage(e.data, '*')
})
</script></body></html>"#;

static PORT: OnceLock<Option<u16>> = OnceLock::new();

fn serve(l: TcpListener) {
    for conn in l.incoming() {
        let Ok(mut c) = conn else { continue };
        std::thread::spawn(move || {
            let _ = c.set_read_timeout(Some(std::time::Duration::from_secs(5)));
            let mut buf = [0u8; 4096];
            let n = c.read(&mut buf).unwrap_or(0);
            let req = String::from_utf8_lossy(&buf[..n]);
            let path = req.split_whitespace().nth(1).unwrap_or("");
            let ok = req.starts_with("GET ") && (path == "/yt.html" || path.starts_with("/yt.html?"));
            let (status, body) = if ok { ("200 OK", PAGE) } else { ("404 Not Found", "not found") };
            let head = format!(
                "HTTP/1.1 {status}\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\nCache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\nReferrer-Policy: strict-origin-when-cross-origin\r\nContent-Security-Policy: default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; frame-src https://www.youtube-nocookie.com\r\nConnection: close\r\n\r\n",
                body.len()
            );
            let _ = c.write_all(head.as_bytes());
            let _ = c.write_all(body.as_bytes());
        });
    }
}

/// The relay's port (started on first use; None if it couldn't listen).
pub fn port() -> Option<u16> {
    *PORT.get_or_init(|| {
        let l = TcpListener::bind("127.0.0.1:0").ok()?;
        let p = l.local_addr().ok()?.port();
        std::thread::spawn(move || serve(l));
        Some(p)
    })
}

#[tauri::command]
pub fn yt_relay() -> Option<u16> {
    port()
}
