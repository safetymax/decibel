package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsWrittenWhenMissing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "decibel.toml")
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Listen != "0.0.0.0:7700" || !c.Join.InviteOnly || c.Join.PowBits != 18 || c.Limits.UploadMaxMB != 25 {
		t.Fatalf("defaults wrong: %+v", c)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("file not written: %v", err)
	}
}

func TestRoundTripPreservesValues(t *testing.T) {
	p := filepath.Join(t.TempDir(), "decibel.toml")
	c, _ := Load(p)
	c.Server.Name = "Max's place"
	c.Limits.MsgPerSec = 2.5
	c.Label.ModLogPublic = true
	if err := c.Save(p); err != nil {
		t.Fatal(err)
	}
	c2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Server.Name != "Max's place" || c2.Limits.MsgPerSec != 2.5 || !c2.Label.ModLogPublic {
		t.Fatalf("round trip lost values: %+v", c2)
	}
}

func TestPasswordHash(t *testing.T) {
	c := Defaults()
	if !c.CheckJoinPassword("") || !c.CheckJoinPassword("anything") {
		t.Fatal("empty password_hash must mean no password")
	}
	c.Join.PasswordHash = HashJoinPassword("hunter2")
	if !c.CheckJoinPassword("hunter2") {
		t.Fatal("correct password rejected")
	}
	if c.CheckJoinPassword("hunter3") || c.CheckJoinPassword("") {
		t.Fatal("wrong password accepted")
	}
}

func TestTLSSource(t *testing.T) {
	cases := []struct {
		tls  TLS
		dev  bool
		want string
	}{
		{TLS{Mode: "tailscale"}, false, "tailscale"},
		{TLS{Mode: "files", CertFile: "a.crt", KeyFile: "a.key"}, false, "files"},
		{TLS{Mode: "files"}, false, "self"}, // no certificate configured: make one from the identity key
		{TLS{Mode: "self"}, false, "self"},
		{TLS{Mode: "files"}, true, "none"}, // --dev keeps plain HTTP on loopback
		{TLS{Mode: "self"}, true, "self"},  // explicit self in dev still gets a certificate
	}
	for _, c := range cases {
		if got := c.tls.Source(c.dev); got != c.want {
			t.Errorf("%+v dev=%v: Source = %q, want %q", c.tls, c.dev, got, c.want)
		}
	}
}

func TestPortMappingOnByDefault(t *testing.T) {
	if !Defaults().Network.PortMapping {
		t.Fatal("port mapping should be on by default (opt-out)")
	}
	p := filepath.Join(t.TempDir(), "d.toml")
	os.WriteFile(p, []byte("[network]\nport_mapping = false\n"), 0o600)
	c, err := Load(p)
	if err != nil || c.Network.PortMapping {
		t.Fatalf("opt-out not read: %+v %v", c.Network, err)
	}
}
