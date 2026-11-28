//! WebSocket to a Decibel server, for the webview (which can't trust a self-signed certificate).

use futures_util::{SinkExt, StreamExt};
use tokio::sync::mpsc;
use tokio_tungstenite::tungstenite::protocol::frame::coding::CloseCode;
use tokio_tungstenite::tungstenite::protocol::CloseFrame;
use tokio_tungstenite::tungstenite::Message;
use tokio_tungstenite::Connector;

/// Close code for "could not connect" (like a browser's abnormal closure).
pub const CLOSE_ABNORMAL: u16 = 1006;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum WsEvent {
    Open,
    Message(String),
    /// TLS showed another server key than the invite's (the seen fingerprint). Ends the socket.
    /// Its own event, never a close code, so a server can't fake it.
    FpMismatch(String),
    Close { code: u16, reason: String },
}

enum Cmd {
    Send(String),
    Close(u16),
}

/// Handle to one socket. Dropping it does not close the socket; call `close`.
pub struct WsHandle {
    tx: mpsc::UnboundedSender<Cmd>,
}

impl WsHandle {
    pub fn send(&self, text: String) {
        let _ = self.tx.send(Cmd::Send(text));
    }
    pub fn close(&self, code: u16) {
        let _ = self.tx.send(Cmd::Close(code));
    }
}

/// Opens `url` (wss://host:port/ws) trusting the server by `fp`, and reports every event to
/// `on_event` exactly once per event, ending with one `Close`. Must be called inside a tokio runtime.
pub fn open(url: String, fp: String, on_event: impl Fn(WsEvent) + Send + Sync + 'static) -> WsHandle {
    let (tx, mut rx) = mpsc::unbounded_channel();
    tokio::spawn(async move {
        let connector = Connector::Rustls(crate::client_config(&fp));
        let ws = match tokio_tungstenite::connect_async_tls_with_config(url.as_str(), None, false, Some(connector)).await {
            Ok((ws, _)) => ws,
            Err(e) => {
                let ev = match crate::mismatch_from(&e) {
                    Some(seen) => WsEvent::FpMismatch(seen),
                    None => WsEvent::Close { code: CLOSE_ABNORMAL, reason: e.to_string() },
                };
                on_event(ev);
                return;
            }
        };
        on_event(WsEvent::Open);
        let (mut sink, mut stream) = ws.split();
        let mut closing: Option<u16> = None;
        let mut close_deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(3600 * 24 * 365);
        loop {
            tokio::select! {
                _ = tokio::time::sleep_until(close_deadline), if closing.is_some() => break, // server never answered the close
                cmd = rx.recv(), if closing.is_none() => match cmd {
                    Some(Cmd::Send(t)) => { if sink.send(Message::Text(t)).await.is_err() { break; } }
                    other => {
                        let code = match other { Some(Cmd::Close(c)) => c, _ => 1000 };
                        closing = Some(code);
                        close_deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(2);
                        let _ = sink.send(Message::Close(Some(CloseFrame { code: CloseCode::from(code), reason: "".into() }))).await;
                    }
                },
                msg = stream.next() => match msg {
                    Some(Ok(Message::Text(t))) => on_event(WsEvent::Message(t)),
                    Some(Ok(Message::Close(f))) => {
                        let (code, reason) = f.map(|f| (u16::from(f.code), f.reason.to_string())).unwrap_or((closing.unwrap_or(1005), String::new()));
                        on_event(WsEvent::Close { code, reason });
                        return;
                    }
                    Some(Ok(_)) => {}
                    Some(Err(_)) | None => break,
                },
            }
        }
        on_event(WsEvent::Close { code: closing.unwrap_or(CLOSE_ABNORMAL), reason: String::new() });
    });
    WsHandle { tx }
}
