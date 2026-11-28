package app

import (
	"testing"

	"decibel/internal/config"
)

func TestValidateAcceptsSelfTLS(t *testing.T) {
	for _, m := range []string{"files", "tailscale", "self"} {
		c := config.Defaults()
		c.TLS.Mode = m
		if err := validate(c); err != nil {
			t.Errorf("mode %q: %v", m, err)
		}
	}
	c := config.Defaults()
	c.TLS.Mode = "bogus"
	if validate(c) == nil {
		t.Error("mode bogus should be rejected")
	}
}
