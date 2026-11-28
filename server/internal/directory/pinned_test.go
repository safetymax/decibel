package directory

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"decibel/internal/ident"
)

func selfSigned(t *testing.T, priv ed25519.PrivateKey) tls.Certificate {
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "decibel"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"127.0.0.1"}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, priv.Public(), priv)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
}

func TestPinnedClient(t *testing.T) {
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{selfSigned(t, priv)}}
	srv.StartTLS()
	defer srv.Close()
	fp := ident.Fingerprint(priv.Public().(ed25519.PublicKey))
	if res, err := PinnedClient(fp, 5*time.Second).Get(srv.URL); err != nil || res.StatusCode != 200 {
		t.Fatalf("pinned fingerprint refused: %v", err)
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	_, err := PinnedClient(ident.Fingerprint(other.Public().(ed25519.PublicKey)), 5*time.Second).Get(srv.URL)
	if err == nil || !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("another server's key accepted: %v", err)
	}
}
