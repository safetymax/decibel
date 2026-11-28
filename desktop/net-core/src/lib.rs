//! Server connections for the desktop app: TLS that trusts a server by the fingerprint in its invite.
//!
//! A Decibel server without a CA certificate uses a self-signed certificate made from its Ed25519
//! identity key, so the certificate key carries the invite's fingerprint. Servers with a CA
//! certificate (Tailscale, Let's Encrypt) are checked the normal way.

pub mod http;
mod verify;
pub mod ws;

use sha2::{Digest, Sha256};
use std::sync::Arc;

pub use verify::FpVerifier;

/// Uppercase hex of the first 16 bytes of SHA-256(Ed25519 public key), as in server/internal/ident.
pub fn fingerprint(ed25519_pub: &[u8]) -> String {
    hex::encode_upper(&Sha256::digest(ed25519_pub)[..16])
}

/// Fingerprint of a certificate's Ed25519 key, or None for other certificates.
pub fn cert_fingerprint(der: &[u8]) -> Option<String> {
    verify::ed25519_key(der).map(|(k, _)| fingerprint(&k))
}

/// Client TLS config that accepts the server whose key matches `expected_fp`, and otherwise
/// requires a certificate from a public certificate authority.
pub fn client_config(expected_fp: &str) -> Arc<rustls::ClientConfig> {
    let mut roots = rustls::RootCertStore::empty();
    roots.extend(webpki_roots::TLS_SERVER_ROOTS.iter().cloned());
    client_config_with_roots(expected_fp, roots)
}

/// Same as [`client_config`] with custom roots (tests).
pub fn client_config_with_roots(expected_fp: &str, roots: rustls::RootCertStore) -> Arc<rustls::ClientConfig> {
    let provider = Arc::new(rustls::crypto::ring::default_provider());
    let verifier = Arc::new(FpVerifier::new(expected_fp, roots, provider.clone()));
    let cfg = rustls::ClientConfig::builder_with_provider(provider)
        .with_safe_default_protocol_versions()
        .expect("ring supports the default protocol versions")
        .dangerous()
        .with_custom_certificate_verifier(verifier)
        .with_no_client_auth();
    Arc::new(cfg)
}

/// If `err` (or anything in its source chain) is our TLS verifier's fingerprint mismatch, the
/// fingerprint the server actually presented. Only a real `rustls::Error` counts (an error message
/// that merely contains the text, e.g. a URL, does not).
pub fn mismatch_from(err: &(dyn std::error::Error + 'static)) -> Option<String> {
    let mut cur: Option<&(dyn std::error::Error + 'static)> = Some(err);
    while let Some(e) = cur {
        if let Some(rustls::Error::General(s)) = e.downcast_ref::<rustls::Error>() {
            if let Some(fp) = s.strip_prefix(verify::MISMATCH_PREFIX) {
                if fp.len() == 32 && fp.chars().all(|c| c.is_ascii_hexdigit()) {
                    return Some(fp.to_string());
                }
            }
        }
        // io::Error keeps its inner error behind get_ref(), not source().
        if let Some(inner) = e.downcast_ref::<std::io::Error>().and_then(|io| io.get_ref()) {
            if let Some(fp) = mismatch_from(inner) {
                return Some(fp);
            }
        }
        cur = e.source();
    }
    None
}

/// Splits a `dbnet` URL from the webview into (host:port, fingerprint, path+query).
/// Linux/macOS: `dbnet://localhost/<host:port>/<fp>/<path>`, Windows: `http://dbnet.localhost/...`.
/// The host:port segment is percent-encoded by the client.
pub fn parse_dbnet(uri: &str) -> Option<(String, String, String)> {
    let rest = ["dbnet://localhost/", "http://dbnet.localhost/", "https://dbnet.localhost/"]
        .iter()
        .find_map(|p| uri.strip_prefix(p))?;
    let mut parts = rest.splitn(3, '/');
    let hp = percent_encoding::percent_decode_str(parts.next()?).decode_utf8().ok()?.to_string();
    let fp = parts.next()?.to_string();
    let path = parts.next()?;
    // host:port only (a name, IPv4 or [IPv6] and a port): no '/', '@', '?', '#' or spaces that could
    // turn "https://{hp}{path}" into a request to another host.
    let host_ok = hp.chars().all(|c| c.is_ascii_alphanumeric() || ".-:[]".contains(c)) && hp.matches(':').count() >= 1;
    if hp.is_empty() || !host_ok || fp.len() != 32 || !fp.chars().all(|c| c.is_ascii_hexdigit()) {
        return None;
    }
    Some((hp, fp.to_ascii_uppercase(), format!("/{path}")))
}

/// Whether the `dbnet` scheme answers a request, and which origin may read the response.
#[derive(Debug, PartialEq, Eq)]
pub enum OriginDecision {
    /// Serve it; `Some(origin)` is echoed as Access-Control-Allow-Origin, `None` sends no CORS header.
    Allow(Option<String>),
    Deny,
}

/// The app's own pages (Linux/macOS `tauri://localhost`, Windows `http(s)://tauri.localhost`) may read
/// server responses; any other page (a link opened inside the webview) is refused, so `dbnet` can't
/// be used to reach hosts on the user's network.
pub fn dbnet_origin(origin: Option<&str>) -> OriginDecision {
    const APP: [&str; 3] = ["tauri://localhost", "http://tauri.localhost", "https://tauri.localhost"];
    match origin {
        None => OriginDecision::Allow(None),
        Some(o) if APP.contains(&o) => OriginDecision::Allow(Some(o.to_string())),
        Some(_) => OriginDecision::Deny,
    }
}
