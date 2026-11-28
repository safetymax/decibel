use decibel_net_core::{client_config_with_roots, fingerprint, mismatch_from};
use rcgen::{BasicConstraints, CertificateParams, IsCa, KeyPair, PKCS_ECDSA_P256_SHA256, PKCS_ED25519};
use rustls::pki_types::{CertificateDer, PrivateKeyDer, PrivatePkcs8KeyDer, ServerName};
use rustls::RootCertStore;
use std::sync::Arc;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::{TcpListener, TcpStream};

/// One-shot TLS 1.3 server on 127.0.0.1 that writes "hi" and returns its address.
async fn serve(cert: CertificateDer<'static>, key: PrivateKeyDer<'static>) -> std::net::SocketAddr {
    let provider = Arc::new(rustls::crypto::ring::default_provider());
    let cfg = rustls::ServerConfig::builder_with_provider(provider)
        .with_protocol_versions(&[&rustls::version::TLS13]).unwrap()
        .with_no_client_auth()
        .with_single_cert(vec![cert], key).unwrap();
    let acceptor = tokio_rustls::TlsAcceptor::from(Arc::new(cfg));
    let l = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = l.local_addr().unwrap();
    tokio::spawn(async move {
        if let Ok((s, _)) = l.accept().await {
            if let Ok(mut t) = acceptor.accept(s).await {
                let _ = t.write_all(b"hi").await;
                let _ = t.shutdown().await;
            }
        }
    });
    addr
}

async fn connect(addr: std::net::SocketAddr, fp: &str, roots: RootCertStore) -> Result<String, std::io::Error> {
    let tcp = TcpStream::connect(addr).await?;
    let c = tokio_rustls::TlsConnector::from(client_config_with_roots(fp, roots));
    let mut t = c.connect(ServerName::try_from("localhost").unwrap(), tcp).await?;
    let mut s = String::new();
    t.read_to_string(&mut s).await?;
    Ok(s)
}

fn self_signed(alg: &'static rcgen::SignatureAlgorithm) -> (CertificateDer<'static>, PrivateKeyDer<'static>, KeyPair) {
    let kp = KeyPair::generate_for(alg).unwrap();
    let cert = CertificateParams::new(vec!["localhost".into()]).unwrap().self_signed(&kp).unwrap();
    let key = PrivateKeyDer::Pkcs8(PrivatePkcs8KeyDer::from(kp.serialize_der()));
    (cert.der().clone(), key, kp)
}

#[test]
fn fingerprint_matches_shared_vectors() {
    let v: serde_json::Value = serde_json::from_str(include_str!("../../../shared/vectors/ident.json")).unwrap();
    let keys = v["keys"].as_array().unwrap();
    assert!(!keys.is_empty());
    for k in keys {
        let pubkey = hex::decode(k["pub"].as_str().unwrap()).unwrap();
        assert_eq!(fingerprint(&pubkey), k["fingerprint"].as_str().unwrap());
    }
}

#[tokio::test]
async fn accepts_selfsigned_with_matching_fp() {
    let (cert, key, kp) = self_signed(&PKCS_ED25519);
    let fp = fingerprint(&kp.public_key_raw());
    let addr = serve(cert, key).await;
    assert_eq!(connect(addr, &fp, RootCertStore::empty()).await.unwrap(), "hi");
}

#[tokio::test]
async fn mismatch_reports_seen_fp() {
    let (cert, key, kp) = self_signed(&PKCS_ED25519);
    let real = fingerprint(&kp.public_key_raw());
    let addr = serve(cert, key).await;
    let err = connect(addr, "00000000000000000000000000000000", RootCertStore::empty()).await.unwrap_err();
    assert_eq!(mismatch_from(&err), Some(real));
}

#[tokio::test]
async fn rejects_selfsigned_ecdsa_cert() {
    let (cert, key, _) = self_signed(&PKCS_ECDSA_P256_SHA256);
    let addr = serve(cert, key).await;
    let err = connect(addr, "00000000000000000000000000000000", RootCertStore::empty()).await.unwrap_err();
    assert_eq!(mismatch_from(&err), None, "an unknown certificate is not a fingerprint change: {err}");
}

#[tokio::test]
async fn accepts_ca_signed_cert_via_roots() {
    let ca_kp = KeyPair::generate_for(&PKCS_ECDSA_P256_SHA256).unwrap();
    let mut ca_params = CertificateParams::new(Vec::<String>::new()).unwrap();
    ca_params.is_ca = IsCa::Ca(BasicConstraints::Unconstrained);
    let ca = ca_params.self_signed(&ca_kp).unwrap();
    let leaf_kp = KeyPair::generate_for(&PKCS_ECDSA_P256_SHA256).unwrap();
    let leaf = CertificateParams::new(vec!["localhost".into()]).unwrap().signed_by(&leaf_kp, &ca, &ca_kp).unwrap();
    let mut roots = RootCertStore::empty();
    roots.add(ca.der().clone()).unwrap();
    let addr = serve(leaf.der().clone(), PrivateKeyDer::Pkcs8(PrivatePkcs8KeyDer::from(leaf_kp.serialize_der()))).await;
    // The invite's fingerprint is the server identity key, which a CA certificate does not carry.
    assert_eq!(connect(addr, "0123456789ABCDEF0123456789ABCDEF", roots).await.unwrap(), "hi");
}

#[test]
fn reads_go_made_selfsigned_cert() {
    let v: serde_json::Value = serde_json::from_str(include_str!("../../../shared/vectors/selfsigned-cert.json")).unwrap();
    let der = hex::decode(v["der_hex"].as_str().unwrap()).unwrap();
    assert_eq!(decibel_net_core::cert_fingerprint(&der), Some(v["fingerprint"].as_str().unwrap().to_string()));
}

#[test]
fn mismatch_needs_a_real_tls_error() {
    let fake = std::io::Error::new(std::io::ErrorKind::Other, "redirect to https://x.invalid/fp_mismatch:0123456789ABCDEF0123456789ABCDEF");
    assert_eq!(mismatch_from(&fake), None);
}

/// Serves `cert` (whose key has the expected fingerprint) but signs the handshake with another key.
#[derive(Debug)]
struct Impostor(Arc<rustls::sign::CertifiedKey>);
impl rustls::server::ResolvesServerCert for Impostor {
    fn resolve(&self, _: rustls::server::ClientHello<'_>) -> Option<Arc<rustls::sign::CertifiedKey>> { Some(self.0.clone()) }
}

#[tokio::test]
async fn rejects_matching_cert_signed_by_another_key() {
    let (cert, _, kp) = self_signed(&PKCS_ED25519);
    let fp = fingerprint(&kp.public_key_raw());
    let other = KeyPair::generate_for(&PKCS_ED25519).unwrap();
    let provider = Arc::new(rustls::crypto::ring::default_provider());
    let signing = provider.key_provider.load_private_key(PrivateKeyDer::Pkcs8(PrivatePkcs8KeyDer::from(other.serialize_der()))).unwrap();
    let ck = Arc::new(rustls::sign::CertifiedKey::new(vec![cert], signing));
    let cfg = rustls::ServerConfig::builder_with_provider(provider)
        .with_protocol_versions(&[&rustls::version::TLS13]).unwrap()
        .with_no_client_auth()
        .with_cert_resolver(Arc::new(Impostor(ck)));
    let acceptor = tokio_rustls::TlsAcceptor::from(Arc::new(cfg));
    let l = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let addr = l.local_addr().unwrap();
    tokio::spawn(async move {
        if let Ok((s, _)) = l.accept().await { let _ = acceptor.accept(s).await; }
    });
    assert!(connect(addr, &fp, RootCertStore::empty()).await.is_err(), "copying a server's certificate without its key must not work");
}
