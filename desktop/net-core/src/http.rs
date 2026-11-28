//! HTTPS requests to a Decibel server (label, files, uploads) trusting it by fingerprint.

use std::collections::HashMap;
use std::sync::Mutex;

#[derive(Debug)]
pub struct HttpResponse {
    pub status: u16,
    pub headers: Vec<(String, String)>,
    pub body: Vec<u8>,
}

#[derive(Debug, PartialEq, Eq)]
pub enum HttpError {
    /// The server presented another key than the invite's: the seen fingerprint.
    FpMismatch(String),
    Other(String),
}

static CLIENTS: Mutex<Option<HashMap<String, reqwest::Client>>> = Mutex::new(None);

fn client(fp: &str) -> Result<reqwest::Client, HttpError> {
    let mut g = CLIENTS.lock().unwrap();
    let map = g.get_or_insert_with(HashMap::new);
    if let Some(c) = map.get(fp) {
        return Ok(c.clone());
    }
    let cfg = (*crate::client_config(fp)).clone();
    // Never follow redirects: the fingerprint pins this one server, and a redirect could carry an
    // upload body or the session header to another host.
    let c = reqwest::Client::builder()
        .use_preconfigured_tls(cfg)
        .redirect(reqwest::redirect::Policy::none())
        .connect_timeout(std::time::Duration::from_secs(10))
        .timeout(std::time::Duration::from_secs(300))
        .build()
        .map_err(|e| HttpError::Other(e.to_string()))?;
    map.insert(fp.to_string(), c.clone());
    Ok(c)
}

/// `method` `https://<host_port><path_query>` with the given headers and body.
pub async fn request(method: &str, host_port: &str, fp: &str, path_query: &str, headers: Vec<(String, String)>, body: Vec<u8>) -> Result<HttpResponse, HttpError> {
    let m = reqwest::Method::from_bytes(method.as_bytes()).map_err(|e| HttpError::Other(e.to_string()))?;
    let mut req = client(fp)?.request(m, format!("https://{host_port}{path_query}"));
    for (k, v) in headers {
        req = req.header(k, v);
    }
    if !body.is_empty() {
        req = req.body(body);
    }
    let res = req.send().await.map_err(|e| match crate::mismatch_from(&e) {
        Some(seen) => HttpError::FpMismatch(seen),
        None => HttpError::Other(e.to_string()),
    })?;
    let status = res.status().as_u16();
    let headers = res.headers().iter().filter_map(|(k, v)| Some((k.to_string(), v.to_str().ok()?.to_string()))).collect();
    let body = res.bytes().await.map_err(|e| HttpError::Other(e.to_string()))?.to_vec();
    Ok(HttpResponse { status, headers, body })
}

/// Whether `url` may be fetched with [`public_get`]: https, or plain http to this computer (tests).
pub fn public_url_ok(url: &str) -> bool {
    let Ok(u) = reqwest::Url::parse(url) else { return false };
    match u.scheme() {
        "https" => u.host_str().is_some(),
        "http" => matches!(u.host_str(), Some("127.0.0.1") | Some("localhost") | Some("[::1]")),
        _ => false,
    }
}

/// GET a public document (a community directory list) the normal way: public certificate authorities,
/// no cookies or credentials, at most `max` bytes, redirects only to https. Returns (status, body).
pub async fn public_get(url: &str, max: usize) -> Result<(u16, Vec<u8>), String> {
    if !public_url_ok(url) {
        return Err("only https addresses".into());
    }
    let mut roots = rustls::RootCertStore::empty();
    roots.extend(webpki_roots::TLS_SERVER_ROOTS.iter().cloned());
    let cfg = rustls::ClientConfig::builder_with_provider(std::sync::Arc::new(rustls::crypto::ring::default_provider()))
        .with_safe_default_protocol_versions()
        .map_err(|e| e.to_string())?
        .with_root_certificates(roots)
        .with_no_client_auth();
    let c = reqwest::Client::builder()
        .use_preconfigured_tls(cfg)
        .redirect(reqwest::redirect::Policy::custom(|a| {
            if a.previous().len() >= 3 || a.url().scheme() != "https" { a.stop() } else { a.follow() }
        }))
        .connect_timeout(std::time::Duration::from_secs(10))
        .timeout(std::time::Duration::from_secs(20))
        .build()
        .map_err(|e| e.to_string())?;
    let mut res = c.get(url).header("user-agent", "Decibel").send().await.map_err(|e| e.to_string())?;
    let status = res.status().as_u16();
    let mut body = Vec::new();
    while let Some(chunk) = res.chunk().await.map_err(|e| e.to_string())? {
        if body.len() + chunk.len() > max {
            return Err("too big".into());
        }
        body.extend_from_slice(&chunk);
    }
    Ok((status, body))
}
