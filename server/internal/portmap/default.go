package portmap

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/jackpal/gateway"
	natpmp "github.com/jackpal/go-nat-pmp"
)

// Default is UPnP IGD first (most home routers), then NAT-PMP (Apple, some others).
func Default() []Mapper { return []Mapper{&upnp{}, &natPMP{}} }

// localIP is this machine's address on the route to the gateway (what the router forwards to).
func localIP() (string, error) {
	gw, err := gateway.DiscoverGateway()
	if err != nil {
		return "", err
	}
	c, err := net.Dial("udp", net.JoinHostPort(gw.String(), "9"))
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

// ---- UPnP IGD (v2 and v1 WANIPConnection, WANPPPConnection) ----

type igdClient interface {
	AddPortMappingCtx(ctx context.Context, remoteHost string, externalPort uint16, protocol string, internalPort uint16, internalClient string, enabled bool, description string, leaseDuration uint32) error
	DeletePortMappingCtx(ctx context.Context, remoteHost string, externalPort uint16, protocol string) error
	GetExternalIPAddressCtx(ctx context.Context) (string, error)
}

type upnp struct {
	c     igdClient
	local func() (string, error) // this machine's LAN address (localIP; replaceable in tests)
}

func (u *upnp) Name() string { return "upnp" }

func (u *upnp) find(ctx context.Context) (igdClient, error) {
	if u.c != nil {
		return u.c, nil
	}
	if cs, _, err := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); err == nil && len(cs) > 0 {
		return cs[0], nil
	}
	if cs, _, err := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); err == nil && len(cs) > 0 {
		return cs[0], nil
	}
	if cs, _, err := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); err == nil && len(cs) > 0 {
		return cs[0], nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, errors.New("no UPnP router found (UPnP may be off in the router)")
}

func (u *upnp) Map(ctx context.Context, port int, lease time.Duration) (Mapping, error) {
	c, err := u.find(ctx)
	if err != nil {
		return Mapping{}, err
	}
	local := u.local
	if local == nil {
		local = localIP
	}
	ip, err := local()
	if err != nil {
		return Mapping{}, err
	}
	secs := uint32(lease / time.Second)
	add := func(secs uint32) error {
		return c.AddPortMappingCtx(ctx, "", uint16(port), "TCP", uint16(port), ip, true, "Decibel", secs)
	}
	err = add(secs)
	if err != nil && strings.Contains(err.Error(), "725") { // OnlyPermanentLeasesSupported (older routers)
		secs = 0
		err = add(0)
	}
	if err != nil {
		u.c = nil // rediscover next time (router may have rebooted)
		return Mapping{}, err
	}
	u.c = c
	ext, err := c.GetExternalIPAddressCtx(ctx)
	if err != nil { // don't leave a port open that nothing will renew or remove
		c.DeletePortMappingCtx(ctx, "", uint16(port), "TCP")
		u.c = nil
		return Mapping{}, err
	}
	// Voice uses UDP on the same port. Best effort: chat works without it.
	udp := c.AddPortMappingCtx(ctx, "", uint16(port), "UDP", uint16(port), ip, true, "Decibel voice", secs) == nil
	return Mapping{ExternalIP: ext, ExternalPort: port, UDP: udp}, nil
}

func (u *upnp) Unmap(ctx context.Context, port int) error {
	if u.c == nil {
		return nil
	}
	u.c.DeletePortMappingCtx(ctx, "", uint16(port), "UDP")
	return u.c.DeletePortMappingCtx(ctx, "", uint16(port), "TCP")
}

// ---- NAT-PMP ----

type natPMP struct{}

func (n *natPMP) Name() string { return "natpmp" }

func (n *natPMP) client(ctx context.Context) (*natpmp.Client, error) {
	gw, err := gateway.DiscoverGateway()
	if err != nil {
		return nil, err
	}
	timeout := 3 * time.Second
	if d, ok := ctx.Deadline(); ok {
		timeout = time.Until(d)
	}
	return natpmp.NewClientWithTimeout(gw, timeout), nil
}

func (n *natPMP) Map(ctx context.Context, port int, lease time.Duration) (Mapping, error) {
	c, err := n.client(ctx)
	if err != nil {
		return Mapping{}, err
	}
	res, err := c.AddPortMapping("tcp", port, port, int(lease/time.Second))
	if err != nil {
		return Mapping{}, err
	}
	a, err := c.GetExternalAddress()
	if err != nil {
		c.AddPortMapping("tcp", port, 0, 0) // remove it again
		return Mapping{}, err
	}
	// Voice: UDP must keep the same port number (it is announced as is).
	udp := false
	if r, err := c.AddPortMapping("udp", port, port, int(lease/time.Second)); err == nil {
		if int(r.MappedExternalPort) == port {
			udp = true
		} else {
			c.AddPortMapping("udp", port, 0, 0)
		}
	}
	return Mapping{ExternalIP: net.IP(a.ExternalIPAddress[:]).String(), ExternalPort: int(res.MappedExternalPort), UDP: udp}, nil
}

func (n *natPMP) Unmap(ctx context.Context, port int) error {
	c, err := n.client(ctx)
	if err != nil {
		return err
	}
	c.AddPortMapping("udp", port, 0, 0)
	_, err = c.AddPortMapping("tcp", port, 0, 0) // lifetime 0 removes the mapping
	return err
}
