package reach

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"decibel/internal/ident"
	"decibel/internal/portmap"
)

const fp = "56475AA75463474C0285DF5DBF2BCAB7"

func dialer(seen string, err error) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) { return seen, err }
}

func TestVerdicts(t *testing.T) {
	ok := portmap.Status{Method: "upnp", ExternalIP: "203.0.113.5", ExternalPort: 7700, UDP: true, Updated: time.Now()}
	cases := []struct {
		name string
		in   Inputs
		want string
		fix  string // substring expected in Fix
	}{
		{"tailscale", Inputs{Tailscale: true}, "tailscale", ""},
		{"router not answered yet", Inputs{MappingEnabled: true, Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "checking", ""},
		{"carrier-grade NAT", Inputs{MappingEnabled: true, Status: portmap.Status{Method: "upnp", ExternalIP: "100.72.1.2", Updated: time.Now()}, Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "no", "Tailscale"},
		{"private address from router", Inputs{MappingEnabled: true, Status: portmap.Status{Method: "natpmp", ExternalIP: "192.168.1.2", Updated: time.Now()}, Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "no", "Tailscale"},
		{"no mapping", Inputs{MappingEnabled: true, Status: portmap.Status{Err: "upnp: no router", Updated: time.Now()}, Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "no", "forward port 7700 (TCP and UDP)"},
		{"mapping off, nothing known", Inputs{Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "no", "Automatic port opening is off"},
		{"router gave another port", Inputs{MappingEnabled: true, Status: portmap.Status{Method: "natpmp", ExternalIP: "203.0.113.5", ExternalPort: 17700, UDP: true, Updated: time.Now()}, Port: 7700, FP: fp, Dial: func(_ context.Context, addr string) (string, error) {
			if addr != "203.0.113.5:17700" {
				return "", errors.New("dialed " + addr)
			}
			return fp, nil
		}}, "yes", ""},
		{"router opened TCP but not UDP", Inputs{MappingEnabled: true, Status: portmap.Status{Method: "upnp", ExternalIP: "203.0.113.5", ExternalPort: 7700, Updated: time.Now()}, Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "yes!", "Voice needs UDP"},
		{"hairpin ok", Inputs{MappingEnabled: true, Status: ok, Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "yes", ""},
		{"hairpin fails", Inputs{MappingEnabled: true, Status: ok, Port: 7700, FP: fp, Dial: dialer("", errors.New("timeout"))}, "probably", "Ask a friend"},
		{"hairpin reaches someone else", Inputs{MappingEnabled: true, Status: ok, Port: 7700, FP: fp, Dial: dialer("FFFF", nil)}, "no", "another"},
		{"manual forward with public_host", Inputs{PublicHost: "kim.example", Port: 7700, FP: fp, Dial: dialer(fp, nil)}, "yes", ""},
		// A Let's Encrypt (files mode) certificate doesn't carry the identity key: a handshake is enough.
		{"CA certificate server reached", Inputs{CACert: true, PublicHost: "club.example.com", Port: 7700, FP: fp, Dial: dialer("", nil)}, "yes", ""},
	}
	for _, c := range cases {
		r := Check(context.Background(), c.in)
		if r.Verdict != c.want && c.want != "yes!" {
			t.Errorf("%s: verdict %q, want %q (%+v)", c.name, r.Verdict, c.want, r)
		}
		if c.fix != "" && !strings.Contains(strings.Join(r.Fix, " "), c.fix) {
			t.Errorf("%s: fix %q lacks %q", c.name, r.Fix, c.fix)
		}
		if c.want == "yes!" { // reachable for chat, but a voice fix is expected
			if r.Verdict != "yes" {
				t.Errorf("%s: verdict %q", c.name, r.Verdict)
			}
			continue
		}
		if c.want == "yes" && len(r.Fix) != 0 {
			t.Errorf("%s: no fix expected, got %q", c.name, r.Fix)
		}
	}
}

func TestHairpinDialChecksFingerprint(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	cert, _ := ident.SelfSignedCert(key, []string{"127.0.0.1"})
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.(*tls.Conn).Handshake()
			c.Close()
		}
	}()
	got, err := TLSDial(context.Background(), l.Addr().String())
	if err != nil || got != ident.Fingerprint(key.Public().(ed25519.PublicKey)) {
		t.Fatalf("TLSDial = %q, %v", got, err)
	}
	if _, err := TLSDial(context.Background(), "127.0.0.1:1"); err == nil {
		t.Fatal("closed port should fail")
	}
}

func TestSharedAddress(t *testing.T) {
	for ip, want := range map[string]bool{"100.64.0.1": true, "100.127.255.254": true, "10.0.0.1": true, "192.168.178.1": true, "203.0.113.5": false, "100.128.0.1": false} {
		if got := NotPublic(net.ParseIP(ip)); got != want {
			t.Errorf("NotPublic(%s) = %v", ip, got)
		}
	}
}

// The admin panel shows buttons for the fixes it can do itself (UX review H2).
func TestActions(t *testing.T) {
	fp := "abc"
	off := Check(context.Background(), Inputs{Port: 7700, FP: fp, Dial: dialer(fp, nil)})
	if strings.Join(off.Actions, ",") != "port_mapping,public_host" {
		t.Fatalf("mapping off: actions %v", off.Actions)
	}
	if strings.Contains(strings.Join(off.Fix, " "), "[network]") || strings.Contains(strings.Join(off.Fix, " "), "Settings >") {
		t.Fatalf("fix text uses settings words: %q", off.Fix)
	}
	dev := Check(context.Background(), Inputs{Port: 7700, FP: fp, MappingSetting: true, Dial: dialer(fp, nil)})
	if strings.Join(dev.Actions, ",") != "public_host" {
		t.Fatalf("setting on, service not running: actions %v", dev.Actions)
	}
	local := Check(context.Background(), Inputs{Port: 7700, FP: fp, LocalOnly: true, Dial: dialer(fp, nil)})
	if local.Verdict != "no" || len(local.Actions) != 0 || !strings.Contains(local.Fix[0], "only accepts connections from this computer") {
		t.Fatalf("loopback: %+v", local)
	}
	yes := Check(context.Background(), Inputs{Port: 7700, FP: fp, PublicHost: "example.org", Dial: dialer(fp, nil)})
	if len(yes.Actions) != 0 {
		t.Fatalf("reachable: actions %v", yes.Actions)
	}
}
