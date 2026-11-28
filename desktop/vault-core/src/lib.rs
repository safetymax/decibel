//! Desktop vault storage: the vault blob (already JSON from the client) is
//! encrypted with AES-256-GCM using a 32-byte key kept in the OS keychain.
//! The keychain is behind a trait so tests run without one.

use aes_gcm::aead::{Aead, KeyInit};
use aes_gcm::{Aes256Gcm, Nonce};
use rand::RngCore;
use std::path::PathBuf;

#[derive(Debug, thiserror::Error)]
pub enum VaultError {
    #[error("keychain: {0}")]
    Keychain(String),
    #[error("io: {0}")]
    Io(#[from] std::io::Error),
    #[error("vault file is damaged or was encrypted with another key")]
    Decrypt,
}

/// Where the vault key lives (OS keychain in the app, memory in tests).
pub trait KeyStore {
    fn get(&self) -> Result<Option<Vec<u8>>, VaultError>;
    fn set(&self, key: &[u8]) -> Result<(), VaultError>;
}

pub struct Vault<K: KeyStore> {
    pub path: PathBuf,
    pub keys: K,
}

impl<K: KeyStore> Vault<K> {
    fn key(&self) -> Result<[u8; 32], VaultError> {
        if let Some(k) = self.keys.get()? {
            if k.len() == 32 {
                let mut out = [0u8; 32];
                out.copy_from_slice(&k);
                return Ok(out);
            }
        }
        let mut k = [0u8; 32];
        rand::thread_rng().fill_bytes(&mut k);
        self.keys.set(&k)?;
        Ok(k)
    }

    /// Returns the decrypted vault, or None if there is no vault yet.
    pub fn load(&self) -> Result<Option<Vec<u8>>, VaultError> {
        let data = match std::fs::read(&self.path) {
            Ok(d) => d,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(None),
            Err(e) => return Err(e.into()),
        };
        if data.len() < 12 + 16 {
            return Err(VaultError::Decrypt);
        }
        let cipher = Aes256Gcm::new_from_slice(&self.key()?).map_err(|_| VaultError::Decrypt)?;
        let (nonce, ct) = data.split_at(12);
        cipher.decrypt(Nonce::from_slice(nonce), ct).map(Some).map_err(|_| VaultError::Decrypt)
    }

    /// Encrypts and writes atomically (temp file + rename).
    pub fn save(&self, plain: &[u8]) -> Result<(), VaultError> {
        let cipher = Aes256Gcm::new_from_slice(&self.key()?).map_err(|_| VaultError::Decrypt)?;
        let mut nonce = [0u8; 12];
        rand::thread_rng().fill_bytes(&mut nonce);
        let ct = cipher.encrypt(Nonce::from_slice(&nonce), plain).map_err(|_| VaultError::Decrypt)?;
        if let Some(dir) = self.path.parent() {
            std::fs::create_dir_all(dir)?;
        }
        let tmp = self.path.with_extension("tmp");
        let mut out = nonce.to_vec();
        out.extend_from_slice(&ct);
        std::fs::write(&tmp, out)?;
        std::fs::rename(&tmp, &self.path)?;
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::cell::RefCell;

    #[derive(Default)]
    struct MemKeys(RefCell<Option<Vec<u8>>>);
    impl KeyStore for MemKeys {
        fn get(&self) -> Result<Option<Vec<u8>>, VaultError> { Ok(self.0.borrow().clone()) }
        fn set(&self, k: &[u8]) -> Result<(), VaultError> { *self.0.borrow_mut() = Some(k.to_vec()); Ok(()) }
    }

    fn tmp(name: &str) -> PathBuf {
        let p = std::env::temp_dir().join(format!("decibel-vault-test-{}-{}", std::process::id(), name));
        let _ = std::fs::remove_file(&p);
        p
    }

    #[test]
    fn vault_round_trip_with_a_mock_keyring() {
        let v = Vault { path: tmp("rt"), keys: MemKeys::default() };
        assert!(v.load().unwrap().is_none());
        v.save(b"{\"v\":1,\"accounts\":[]}").unwrap();
        assert_eq!(v.load().unwrap().unwrap(), b"{\"v\":1,\"accounts\":[]}");
        let raw = std::fs::read(&v.path).unwrap();
        assert!(!raw.windows(8).any(|w| w == b"accounts"), "stored in plaintext");
    }

    #[test]
    fn other_key_cannot_decrypt() {
        let p = tmp("other");
        Vault { path: p.clone(), keys: MemKeys::default() }.save(b"secret").unwrap();
        let other = Vault { path: p, keys: MemKeys::default() };
        assert!(matches!(other.load(), Err(VaultError::Decrypt)));
    }
}
