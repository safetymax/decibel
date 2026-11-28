package directory

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"decibel/internal/ident"
)

// PinnedClient talks to another Decibel server trusting it the way the desktop app does: a
// certificate carrying the Ed25519 key with fingerprint fp is that server; a self-signed Ed25519
// certificate with another key is a changed server (refused); anything else must be a normal
// CA certificate for the host name.
func PinnedClient(fp string, timeout time.Duration) *http.Client {
	fp = strings.ToUpper(strings.ReplaceAll(fp, "-", ""))
	verify := func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("no certificate")
		}
		leaf := cs.PeerCertificates[0]
		if pub, ok := leaf.PublicKey.(ed25519.PublicKey); ok {
			if ident.Fingerprint(pub) == fp {
				return nil
			}
			if leaf.Issuer.String() == leaf.Subject.String() {
				return ErrKeyChanged
			}
		}
		host := cs.ServerName
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		inter := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			inter.AddCert(c)
		}
		_, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: inter})
		return err
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12, VerifyConnection: verify}}
	return &http.Client{Timeout: timeout, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
