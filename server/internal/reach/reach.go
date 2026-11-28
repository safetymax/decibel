// Package reach answers the host's question "can friends reach my server from the internet?"
// honestly, without contacting any outside service: from what the router said (portmap), whether
// that address is shared by many homes, and a test connection to the public address.
package reach

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"strconv"
	"time"

	"decibel/internal/ident"
	"decibel/internal/portmap"
)

type Step struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	OK     bool   `json:"ok"`
}

type Report struct {
	Verdict    string   `json:"verdict"` // "yes" | "probably" | "no" | "tailscale" | "checking"
	PublicAddr string   `json:"public_addr"`
	Mapping    string   `json:"mapping"`
	Checks     []Step   `json:"checks"`
	Fix        []string `json:"fix"`
	// Actions the admin panel offers as buttons: "port_mapping" (turn automatic port opening on),
	// "public_host" (enter the address friends use).
	Actions []string `json:"actions,omitempty"`
}

type Inputs struct {
	Tailscale      bool
	MappingEnabled bool // the portmap service runs
	MappingSetting bool // [network] port_mapping is on (it can be on without the service: --dev, loopback)
	LocalOnly      bool // the server listens only on this computer (127.0.0.1)
	Status         portmap.Status
	PublicHost     string // server.public_host (a domain or address the host set up)
	CACert         bool   // TLS from files (e.g. Let's Encrypt): the certificate doesn't carry the identity key
	Port           int
	FP             string
	// Dial connects to addr and returns the fingerprint of the server key it presents.
	Dial func(ctx context.Context, addr string) (string, error)
}

const tailscaleGuide = "Use Tailscale: install it on this computer and your friends' devices, then use the server's Tailscale name. The host guide explains it step by step."

// Check runs the self-test. It takes at most a few seconds (one test connection).
func Check(ctx context.Context, in Inputs) Report {
	if in.Tailscale {
		return Report{Verdict: "tailscale", Mapping: "not needed", Checks: []Step{{Name: "Network", Result: "Tailscale (private network)", OK: true}}}
	}
	if in.LocalOnly {
		return Report{Verdict: "no", Mapping: "not used", Checks: []Step{{Name: "Network", Result: "the server listens only on this computer", OK: false}},
			Fix: []string{"The server only accepts connections from this computer. In the admin panel's Settings, open Advanced and set the listen address to 0.0.0.0 (all networks) with your port, then restart."}}
	}
	r := Report{Mapping: mappingText(in)}
	r.Checks = append(r.Checks, Step{Name: "Router port", Result: r.Mapping, OK: in.Status.Method != ""})
	if in.MappingEnabled && in.Status.Updated.IsZero() && in.PublicHost == "" {
		r.Verdict = "checking"
		return r
	}
	ip := net.ParseIP(in.Status.ExternalIP)
	if ip != nil && NotPublic(ip) {
		r.Verdict = "no"
		r.Checks = append(r.Checks, Step{Name: "Public address", Result: in.Status.ExternalIP + " is shared by many homes", OK: false})
		r.Fix = []string{"Your internet provider shares one public address between many homes, so friends can't reach this computer directly. " + tailscaleGuide}
		return r
	}
	host, port := in.PublicHost, in.Port
	if ip != nil {
		host = in.Status.ExternalIP
		if in.Status.ExternalPort != 0 { // the router may assign another public port
			port = in.Status.ExternalPort
		}
	}
	if host == "" {
		r.Verdict = "no"
		if in.MappingEnabled {
			r.Fix = []string{fmt.Sprintf("Your router didn't open the port. Allow automatic port sharing (UPnP) for this computer in the router settings (FRITZ!Box: Internet > Permit Access > this device), or forward port %d (TCP and UDP) to this computer by hand and enter the address friends use.", in.Port), tailscaleGuide}
			r.Actions = []string{"public_host"}
		} else {
			r.Fix = []string{fmt.Sprintf("Automatic port opening is off. Turn it on, or forward port %d (TCP and UDP) to this computer in the router and enter the address friends use.", in.Port), tailscaleGuide}
			r.Actions = []string{"public_host"}
			if !in.MappingSetting {
				r.Actions = []string{"port_mapping", "public_host"}
			}
		}
		return r
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	r.PublicAddr = addr
	r.Checks = append(r.Checks, Step{Name: "Public address", Result: addr, OK: true})
	dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	seen, err := in.Dial(dctx, addr)
	cancel()
	switch {
	case err == nil && (seen == in.FP || (in.CACert && seen == "")):
		r.Verdict = "yes"
		r.Checks = append(r.Checks, Step{Name: "Test connection", Result: "reached this server at " + addr, OK: true})
	case err == nil:
		r.Verdict = "no"
		r.Checks = append(r.Checks, Step{Name: "Test connection", Result: addr + " answered with another server's key", OK: false})
		r.Fix = []string{fmt.Sprintf("%s leads to another server or device. Check that the router forwards port %d (TCP and UDP) to this computer.", addr, in.Port)}
	default:
		r.Verdict = "probably"
		r.Checks = append(r.Checks, Step{Name: "Test connection", Result: "could not test from inside your network", OK: false})
		r.Fix = []string{"Many routers can't test this from inside the home network. Ask a friend to open your invite to be sure."}
	}
	// Voice uses UDP on the same port. It can't be tested from inside, so say what we know.
	switch {
	case in.Status.Method != "" && in.Status.UDP:
		r.Checks = append(r.Checks, Step{Name: "Voice (UDP)", Result: fmt.Sprintf("the router forwards UDP port %d too", in.Port), OK: true})
	case in.Status.Method != "":
		r.Checks = append(r.Checks, Step{Name: "Voice (UDP)", Result: "the router did not open UDP", OK: false})
		r.Fix = append(r.Fix, fmt.Sprintf("Voice needs UDP port %d as well. Forward it to this computer in the router.", in.Port))
	default:
		r.Checks = append(r.Checks, Step{Name: "Voice (UDP)", Result: fmt.Sprintf("forward UDP port %d too (same number as TCP)", in.Port), OK: false})
	}
	return r
}

func mappingText(in Inputs) string {
	switch {
	case in.Status.Method != "":
		return fmt.Sprintf("open (%s, public address %s)", map[string]string{"upnp": "UPnP", "natpmp": "NAT-PMP"}[in.Status.Method], in.Status.ExternalIP)
	case !in.MappingEnabled:
		return "automatic port opening is off"
	case in.Status.Updated.IsZero():
		return "asking the router…"
	default:
		return "the router didn't open it (" + in.Status.Err + ")"
	}
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// NotPublic is true for addresses friends on the internet can't reach: private ranges, loopback,
// link-local and carrier-grade NAT (100.64.0.0/10).
func NotPublic(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || cgnat.Contains(ip)
}

// TLSDial is the default Inputs.Dial: a TLS handshake that reports the server key's fingerprint.
// A CA certificate (not our identity key) reports "" with no error.
func TLSDial(ctx context.Context, addr string) (string, error) {
	var seen string
	d := tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			if len(raw) > 0 {
				seen, _ = ident.CertFingerprint(raw[0])
			}
			return nil
		}}}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	c.Close()
	return seen, nil
}
