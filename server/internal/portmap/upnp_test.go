package portmap

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeIGD struct {
	addErrs []error // returned by successive AddPortMapping calls
	leases  []uint32
	ipErr   error
	deleted int
}

func (f *fakeIGD) AddPortMappingCtx(_ context.Context, _ string, _ uint16, _ string, _ uint16, _ string, _ bool, _ string, lease uint32) error {
	f.leases = append(f.leases, lease)
	if len(f.addErrs) > 0 {
		e := f.addErrs[0]
		f.addErrs = f.addErrs[1:]
		return e
	}
	return nil
}
func (f *fakeIGD) DeletePortMappingCtx(context.Context, string, uint16, string) error {
	f.deleted++
	return nil
}
func (f *fakeIGD) GetExternalIPAddressCtx(context.Context) (string, error) {
	return "203.0.113.5", f.ipErr
}

func TestUPnPRetriesWithPermanentLeaseOnOldRouters(t *testing.T) {
	igd := &fakeIGD{addErrs: []error{errors.New("SOAP fault 725: OnlyPermanentLeasesSupported")}}
	u := &upnp{c: igd, local: func() (string, error) { return "192.168.1.10", nil }}
	m, err := u.Map(context.Background(), 7700, time.Hour)
	if err != nil || m.ExternalIP != "203.0.113.5" || m.ExternalPort != 7700 {
		t.Fatalf("Map = %+v, %v", m, err)
	}
	// TCP 3600 (refused), TCP 0, then the voice UDP mapping with the same permanent lease.
	if len(igd.leases) != 3 || igd.leases[0] != 3600 || igd.leases[1] != 0 || igd.leases[2] != 0 {
		t.Fatalf("leases tried %v, want [3600 0 0]", igd.leases)
	}
	if !m.UDP {
		t.Fatal("UDP not mapped")
	}
}

func TestUPnPRemovesMappingWhenAddressUnknown(t *testing.T) {
	igd := &fakeIGD{ipErr: errors.New("no address")}
	u := &upnp{c: igd, local: func() (string, error) { return "192.168.1.10", nil }}
	if _, err := u.Map(context.Background(), 7700, time.Hour); err == nil {
		t.Fatal("expected an error")
	}
	if igd.deleted != 1 {
		t.Fatalf("mapping left open (deleted %d times)", igd.deleted)
	}
}
