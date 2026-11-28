//! Thin wasm-bindgen wrapper around vodozemac's Olm for Decibel DMs.
//! Everything crosses the boundary as strings (base64 / JSON) to keep the JS side simple.
use base64::engine::general_purpose::STANDARD_NO_PAD as B64;
use base64::Engine;
use vodozemac::olm::{Account, AccountPickle, OlmMessage, PreKeyMessage, Session, SessionConfig, SessionPickle};
use vodozemac::Curve25519PublicKey;
use wasm_bindgen::prelude::*;

fn err(e: impl std::fmt::Display) -> JsError {
    JsError::new(&e.to_string())
}

fn key32(k: &[u8]) -> Result<[u8; 32], JsError> {
    k.try_into().map_err(|_| JsError::new("pickle key must be 32 bytes"))
}

/// One device's Olm identity (Curve25519 + Ed25519) and its one-time keys.
#[wasm_bindgen]
pub struct Device {
    acc: Account,
}

#[wasm_bindgen]
impl Device {
    #[wasm_bindgen(constructor)]
    pub fn new() -> Device {
        Device { acc: Account::new() }
    }

    /// Restore from `pickle()` output with the same 32-byte key.
    pub fn restore(pickle: &str, key: &[u8]) -> Result<Device, JsError> {
        let p = AccountPickle::from_encrypted(pickle, &key32(key)?).map_err(err)?;
        Ok(Device { acc: Account::from_pickle(p) })
    }

    /// Encrypted snapshot (store it; the key stays in the vault).
    pub fn pickle(&self, key: &[u8]) -> Result<String, JsError> {
        Ok(self.acc.pickle().encrypt(&key32(key)?))
    }

    pub fn curve25519(&self) -> String {
        self.acc.curve25519_key().to_base64()
    }

    pub fn ed25519(&self) -> String {
        self.acc.ed25519_key().to_base64()
    }

    /// Sign with the device's Ed25519 key (base64 signature).
    pub fn sign(&self, message: &str) -> String {
        self.acc.sign(message).to_base64()
    }

    /// Make n new one-time keys; returns JSON [{"id","key"}] of all unpublished keys.
    pub fn new_one_time_keys(&mut self, n: usize) -> String {
        self.acc.generate_one_time_keys(n);
        let ks: Vec<_> = self.acc.one_time_keys().iter().map(|(id, k)| serde_json::json!({"id": id.to_base64(), "key": k.to_base64()})).collect();
        serde_json::Value::Array(ks).to_string()
    }

    /// Make a fallback key (used when one-time keys run out); returns JSON {"id","key"}.
    pub fn new_fallback_key(&mut self) -> String {
        self.acc.generate_fallback_key();
        match self.acc.fallback_key().iter().next() {
            Some((id, k)) => serde_json::json!({"id": id.to_base64(), "key": k.to_base64()}).to_string(),
            None => "null".into(),
        }
    }

    pub fn mark_published(&mut self) {
        self.acc.mark_keys_as_published();
    }

    /// Start a session to another device with its identity key and one of its one-time (or fallback) keys.
    pub fn outbound(&self, their_curve: &str, their_one_time_key: &str) -> Result<OlmSession, JsError> {
        let ik = Curve25519PublicKey::from_base64(their_curve).map_err(err)?;
        let otk = Curve25519PublicKey::from_base64(their_one_time_key).map_err(err)?;
        Ok(OlmSession { s: self.acc.create_outbound_session(SessionConfig::version_2(), ik, otk) })
    }

    /// Accept the first (pre-key) message of a new session. Returns the session; read `plaintext` once.
    pub fn inbound(&mut self, their_curve: &str, prekey_body: &str) -> Result<Inbound, JsError> {
        let ik = Curve25519PublicKey::from_base64(their_curve).map_err(err)?;
        let m = PreKeyMessage::from_base64(prekey_body).map_err(err)?;
        let r = self.acc.create_inbound_session(ik, &m).map_err(err)?;
        Ok(Inbound { session: Some(r.session), plaintext: String::from_utf8_lossy(&r.plaintext).into_owned() })
    }
}

impl Default for Device {
    fn default() -> Self {
        Self::new()
    }
}

#[wasm_bindgen]
pub struct Inbound {
    session: Option<Session>,
    plaintext: String,
}

#[wasm_bindgen]
impl Inbound {
    #[wasm_bindgen(getter)]
    pub fn plaintext(&self) -> String {
        self.plaintext.clone()
    }
    /// Take the session out (only once).
    pub fn session(&mut self) -> Result<OlmSession, JsError> {
        self.session.take().map(|s| OlmSession { s }).ok_or_else(|| JsError::new("session already taken"))
    }
}

/// A double-ratchet session with one other device.
#[wasm_bindgen]
pub struct OlmSession {
    s: Session,
}

#[wasm_bindgen]
impl OlmSession {
    pub fn restore(pickle: &str, key: &[u8]) -> Result<OlmSession, JsError> {
        let p = SessionPickle::from_encrypted(pickle, &key32(key)?).map_err(err)?;
        Ok(OlmSession { s: Session::from_pickle(p) })
    }

    pub fn pickle(&self, key: &[u8]) -> Result<String, JsError> {
        Ok(self.s.pickle().encrypt(&key32(key)?))
    }

    pub fn id(&self) -> String {
        self.s.session_id()
    }

    /// Encrypt; returns JSON {"type": 0 (pre-key) | 1 (normal), "body": base64}.
    pub fn encrypt(&mut self, plaintext: &str) -> String {
        let (t, body) = match self.s.encrypt(plaintext) {
            OlmMessage::PreKey(m) => (0, m.to_base64()),
            OlmMessage::Normal(m) => (1, m.to_base64()),
        };
        serde_json::json!({"type": t, "body": body}).to_string()
    }

    pub fn decrypt(&mut self, msg_type: u8, body: &str) -> Result<String, JsError> {
        let m = OlmMessage::from_parts(msg_type as usize, &B64.decode(body.trim_end_matches('=')).map_err(err)?).map_err(err)?;
        let p = self.s.decrypt(&m).map_err(err)?;
        String::from_utf8(p).map_err(err)
    }

    /// Does this pre-key message belong to this session (avoids making a second session)?
    pub fn matches(&self, their_curve: &str, prekey_body: &str) -> bool {
        let (Ok(ik), Ok(m)) = (Curve25519PublicKey::from_base64(their_curve), PreKeyMessage::from_base64(prekey_body)) else { return false };
        self.s.session_keys() == m.session_keys() && m.identity_key() == ik
    }
}

/// Verify a device Ed25519 signature (base64 key and signature).
#[wasm_bindgen]
pub fn verify_ed25519(key: &str, message: &str, signature: &str) -> bool {
    let (Ok(k), Ok(s)) = (vodozemac::Ed25519PublicKey::from_base64(key), vodozemac::Ed25519Signature::from_base64(signature)) else { return false };
    k.verify(message.as_bytes(), &s).is_ok()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn roundtrip_and_pickles() {
        let alice = Device::new();
        let mut bob = Device::new();
        let otks: serde_json::Value = serde_json::from_str(&bob.new_one_time_keys(2)).unwrap();
        bob.mark_published();
        let otk = otks[0]["key"].as_str().unwrap();
        let mut a = alice.outbound(&bob.curve25519(), otk).unwrap();
        let m: serde_json::Value = serde_json::from_str(&a.encrypt("hello")).unwrap();
        assert_eq!(m["type"], 0);
        let mut ib = bob.inbound(&alice.curve25519(), m["body"].as_str().unwrap()).unwrap();
        assert_eq!(ib.plaintext(), "hello");
        let mut b = ib.session().unwrap();
        assert!(b.matches(&alice.curve25519(), m["body"].as_str().unwrap()));
        let key = [7u8; 32];
        let mut b = OlmSession::restore(&b.pickle(&key).unwrap(), &key).unwrap();
        let r: serde_json::Value = serde_json::from_str(&b.encrypt("hi back")).unwrap();
        assert_eq!(a.decrypt(r["type"].as_u64().unwrap() as u8, r["body"].as_str().unwrap()).unwrap(), "hi back");
        let bob2 = Device::restore(&bob.pickle(&key).unwrap(), &key).unwrap();
        assert_eq!(bob2.curve25519(), bob.curve25519());
        let sig = bob2.sign("card");
        assert!(verify_ed25519(&bob2.ed25519(), "card", &sig));
        assert!(!verify_ed25519(&bob2.ed25519(), "card2", &sig));
    }
}
