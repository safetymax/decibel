package ident

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func leafOf(t *testing.T, c tls.Certificate) *x509.Certificate {
	t.Helper()
	l, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestSelfSignedCertKeyIsIdentityKey(t *testing.T) {
	key := newKey(t)
	want := Fingerprint(key.Public().(ed25519.PublicKey))
	for i := 0; i < 2; i++ { // regenerated on every start: the key must stay the same
		c, err := SelfSignedCert(key, nil)
		if err != nil {
			t.Fatal(err)
		}
		pub, ok := leafOf(t, c).PublicKey.(ed25519.PublicKey)
		if !ok || !pub.Equal(key.Public()) {
			t.Fatalf("generation %d: certificate key is not the identity key", i)
		}
		fp, err := CertFingerprint(c.Certificate[0])
		if err != nil || fp != want {
			t.Fatalf("generation %d: CertFingerprint = %q, %v; want %q", i, fp, err, want)
		}
	}
}

func TestSelfSignedCertHosts(t *testing.T) {
	c, err := SelfSignedCert(newKey(t), []string{"203.0.113.5", "kim.example"})
	if err != nil {
		t.Fatal(err)
	}
	l := leafOf(t, c)
	if len(l.IPAddresses) != 1 || !l.IPAddresses[0].Equal(net.ParseIP("203.0.113.5")) {
		t.Errorf("IPAddresses = %v", l.IPAddresses)
	}
	if len(l.DNSNames) != 1 || l.DNSNames[0] != "kim.example" {
		t.Errorf("DNSNames = %v", l.DNSNames)
	}
	if l.NotAfter.Sub(time.Now()) < 10*365*24*time.Hour {
		t.Errorf("valid until %v, want at least 10 years", l.NotAfter)
	}
}

func TestCertFingerprintRejectsNonEd25519(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler()) // ECDSA/RSA test cert
	defer srv.Close()
	if _, err := CertFingerprint(srv.TLS.Certificates[0].Certificate[0]); err == nil {
		t.Fatal("expected an error for a non-Ed25519 certificate")
	}
}

func TestSelfSignedTLSHandshake(t *testing.T) {
	key := newKey(t)
	c, err := SelfSignedCert(key, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{c}}
	srv.StartTLS()
	defer srv.Close()
	var seen string
	cl := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			fp, err := CertFingerprint(raw[0])
			seen = fp
			return err
		},
	}}}
	res, err := cl.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if want := Fingerprint(key.Public().(ed25519.PublicKey)); seen != want {
		t.Fatalf("seen fingerprint %q, want %q", seen, want)
	}
}
