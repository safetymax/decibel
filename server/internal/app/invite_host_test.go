package app

import (
	"strings"
	"testing"
	"time"

	"decibel/internal/config"
	"decibel/internal/portmap"
)

func TestInviteUsesMappedIPWhenNoPublicHost(t *testing.T) {
	a := &App{FP: "AB"}
	c := config.Defaults()
	c.Server.Listen = "0.0.0.0:7700"
	a.cfg.Store(c)
	a.PortMap = portmap.Static(portmap.Status{Method: "upnp", ExternalIP: "203.0.113.5", ExternalPort: 7700})
	if l := a.InviteLink("x"); !strings.HasPrefix(l, "decibel://203.0.113.5:7700/") {
		t.Fatalf("link %s", l)
	}
	a.PortMap = portmap.Static(portmap.Status{Method: "upnp", ExternalIP: "100.72.1.2", ExternalPort: 7700}) // shared address: useless
	if l := a.InviteLink("x"); strings.Contains(l, "100.72.1.2") {
		t.Fatalf("link uses a carrier-grade NAT address: %s", l)
	}
	a.PortMap = portmap.Static(portmap.Status{Method: "natpmp", ExternalIP: "203.0.113.5", ExternalPort: 17700})
	if l := a.InviteLink("x"); !strings.HasPrefix(l, "decibel://203.0.113.5:17700/") {
		t.Fatalf("link should use the port the router assigned: %s", l)
	}
	cf := config.Defaults()
	cf.Server.Listen = "0.0.0.0:7700"
	cf.TLS.CertFile, cf.TLS.KeyFile = "a.crt", "a.key" // CA certificate for a hostname: a raw IP would fail its check
	a.cfg.Store(cf)
	a.PortMap = portmap.Static(portmap.Status{Method: "upnp", ExternalIP: "203.0.113.5", ExternalPort: 7700})
	if l := a.InviteLink("x"); strings.Contains(l, "203.0.113.5") {
		t.Fatalf("files-mode server must not invite to the router IP: %s", l)
	}
	c2 := config.Defaults()
	c2.Server.Listen = "0.0.0.0:7700"
	c2.Server.PublicHost = "kim.example"
	a.cfg.Store(c2)
	a.PortMap = portmap.Static(portmap.Status{Method: "upnp", ExternalIP: "203.0.113.5", ExternalPort: 7700})
	if l := a.InviteLink("x"); !strings.HasPrefix(l, "decibel://kim.example:7700/") {
		t.Fatalf("public_host should win: %s", l)
	}
}

func nowForTest() time.Time { return time.Now() }
