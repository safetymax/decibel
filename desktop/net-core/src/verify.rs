use rustls::client::danger::{HandshakeSignatureValid, ServerCertVerified, ServerCertVerifier};
use rustls::client::WebPkiServerVerifier;
use rustls::crypto::{verify_tls12_signature, verify_tls13_signature, CryptoProvider};
use rustls::pki_types::{CertificateDer, ServerName, UnixTime};
use rustls::{DigitallySignedStruct, Error, SignatureScheme};
use std::sync::Arc;
use x509_parser::prelude::*;

pub(crate) const MISMATCH_PREFIX: &str = "fp_mismatch:";
const OID_ED25519: &str = "1.3.101.112";

/// Accepts a certificate whose Ed25519 key has the expected fingerprint. A self-signed Ed25519
/// certificate with another fingerprint is a changed server identity (`fp_mismatch:<seen>`).
/// Anything else goes through normal web PKI checks.
#[derive(Debug)]
pub struct FpVerifier {
    expected: String,
    /// None when there are no roots: then only the fingerprint can make a certificate trusted.
    fallback: Option<Arc<WebPkiServerVerifier>>,
    provider: Arc<CryptoProvider>,
}

impl FpVerifier {
    pub fn new(expected_fp: &str, roots: rustls::RootCertStore, provider: Arc<CryptoProvider>) -> Self {
        // The builder fails on an empty root store; then no CA certificate is trusted at all.
        let fallback = WebPkiServerVerifier::builder_with_provider(Arc::new(roots), provider.clone()).build().ok();
        Self { expected: expected_fp.to_ascii_uppercase(), fallback, provider }
    }
}

/// (Ed25519 public key, is self-signed) for an Ed25519 certificate.
pub(crate) fn ed25519_key(der: &[u8]) -> Option<(Vec<u8>, bool)> {
    let (_, cert) = X509Certificate::from_der(der).ok()?;
    let spki = cert.public_key();
    if spki.algorithm.algorithm.to_id_string() != OID_ED25519 {
        return None;
    }
    Some((spki.subject_public_key.data.to_vec(), cert.issuer() == cert.subject()))
}

impl ServerCertVerifier for FpVerifier {
    fn verify_server_cert(
        &self,
        end_entity: &CertificateDer<'_>,
        intermediates: &[CertificateDer<'_>],
        server_name: &ServerName<'_>,
        ocsp: &[u8],
        now: UnixTime,
    ) -> Result<ServerCertVerified, Error> {
        if let Some((key, self_signed)) = ed25519_key(end_entity) {
            let fp = crate::fingerprint(&key);
            if fp == self.expected {
                return Ok(ServerCertVerified::assertion());
            }
            if self_signed {
                return Err(Error::General(format!("{MISMATCH_PREFIX}{fp}")));
            }
        }
        match &self.fallback {
            Some(f) => f.verify_server_cert(end_entity, intermediates, server_name, ocsp, now),
            None => Err(Error::InvalidCertificate(rustls::CertificateError::UnknownIssuer)),
        }
    }

    fn verify_tls12_signature(&self, message: &[u8], cert: &CertificateDer<'_>, dss: &DigitallySignedStruct) -> Result<HandshakeSignatureValid, Error> {
        verify_tls12_signature(message, cert, dss, &self.provider.signature_verification_algorithms)
    }

    fn verify_tls13_signature(&self, message: &[u8], cert: &CertificateDer<'_>, dss: &DigitallySignedStruct) -> Result<HandshakeSignatureValid, Error> {
        verify_tls13_signature(message, cert, dss, &self.provider.signature_verification_algorithms)
    }

    fn supported_verify_schemes(&self) -> Vec<SignatureScheme> {
        self.provider.signature_verification_algorithms.supported_schemes()
    }
}
