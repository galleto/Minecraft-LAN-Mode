package cookieremote

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway2"
	"github.com/huin/goupnp/soap"
	natpmp "github.com/jackpal/go-nat-pmp"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

const label = "Cookie-remote"

// gate pide al modem que deje pasar un puerto. nil: el modem no lo ofrece.
type gate interface {
	open(ctx context.Context, home netip.Addr, port uint16, life time.Duration) error
	close(ctx context.Context, port uint16) error
}

func findGate(ctx context.Context, home netip.Addr) (gate, netip.Addr) {
	var up, pmp gate
	var upIP, pmpIP netip.Addr
	both(func() { up, upIP = findUPnP(ctx) }, func() { pmp, pmpIP = findPMP(home) })
	if up != nil {
		return up, upIP
	}
	return pmp, pmpIP
}

// wanConn es lo comun a las tres versiones de UPnP.
type wanConn interface {
	GetExternalIPAddressCtx(context.Context) (string, error)
	AddPortMappingCtx(ctx context.Context, host string, external uint16, proto string, internal uint16, client string, on bool, about string, lease uint32) error
	DeletePortMappingCtx(ctx context.Context, host string, external uint16, proto string) error
}

type upnpGate struct{ c wanConn }

func findUPnP(ctx context.Context) (gate, netip.Addr) {
	found := make(chan []wanConn, 3)
	search := func(f func() []wanConn) { go func() { found <- f() }() }
	search(func() []wanConn { l, _, _ := internetgateway2.NewWANIPConnection2ClientsCtx(ctx); return conns(l) })
	search(func() []wanConn { l, _, _ := internetgateway2.NewWANIPConnection1ClientsCtx(ctx); return conns(l) })
	search(func() []wanConn { l, _, _ := internetgateway2.NewWANPPPConnection1ClientsCtx(ctx); return conns(l) })
	var first gate
	var ip netip.Addr
	for range 3 {
		var list []wanConn
		select {
		case list = <-found:
		case <-ctx.Done():
			return first, ip
		}
		for _, c := range list {
			s, err := c.GetExternalIPAddressCtx(ctx)
			a, bad := netip.ParseAddr(s)
			if err != nil || bad != nil || a.IsUnspecified() {
				continue // una conexion que el modem no usa
			}
			if first == nil || public4(a) && !public4(ip) {
				first, ip = upnpGate{c}, a
			}
		}
	}
	return first, ip
}

func conns[T wanConn](list []T) (out []wanConn) {
	for _, c := range list {
		out = append(out, c)
	}
	return
}

func (g upnpGate) open(ctx context.Context, home netip.Addr, port uint16, life time.Duration) error {
	err := g.c.AddPortMappingCtx(ctx, "", port, "TCP", port, home.String(), true, label, uint32(life.Seconds()))
	var fault *soap.SOAPFaultError
	if errors.As(err, &fault) && fault.Detail.UPnPError.Errorcode == 725 { // solo admite permisos sin caducidad: se quita al cerrar
		err = g.c.AddPortMappingCtx(ctx, "", port, "TCP", port, home.String(), true, label, 0)
	}
	return err
}

func (g upnpGate) close(ctx context.Context, port uint16) error {
	return g.c.DeletePortMappingCtx(ctx, "", port, "TCP")
}

type pmpGate struct{ c *natpmp.Client }

// findPMP prueba las dos direcciones habituales de un modem. Si no hay nadie, no pasa nada.
func findPMP(home netip.Addr) (gate, netip.Addr) {
	var out [2]gate
	var ips [2]netip.Addr
	try := func(i int, last byte) func() {
		return func() {
			b := home.As4()
			b[3] = last
			if at := netip.AddrFrom4(b); at != home {
				c := natpmp.NewClientWithTimeout(at.AsSlice(), 2*time.Second)
				if r, err := c.GetExternalAddress(); err == nil {
					out[i], ips[i] = pmpGate{c}, netip.AddrFrom4(r.ExternalIPAddress)
				}
			}
		}
	}
	both(try(0, 1), try(1, 254))
	if out[0] != nil {
		return out[0], ips[0]
	}
	return out[1], ips[1]
}

func (g pmpGate) open(_ context.Context, _ netip.Addr, port uint16, life time.Duration) error {
	r, err := g.c.AddPortMapping("tcp", int(port), int(port), int(life.Seconds()))
	if err == nil && r.MappedExternalPort != port {
		g.c.AddPortMapping("tcp", int(port), 0, 0)
		return errors.New(idioma.T("el módem dio otro puerto"))
	}
	return err
}

func (g pmpGate) close(_ context.Context, port uint16) error {
	_, err := g.c.AddPortMapping("tcp", int(port), 0, 0)
	return err
}

// openV6 pide al modem que deje pasar IPv6. Muchos no lo ofrecen; entonces solo se sabe
// probando. close es nil si no hizo nada.
func openV6(ctx context.Context, to netip.Addr, port uint16, life time.Duration) (close func()) {
	list, _, _ := internetgateway2.NewWANIPv6FirewallControl1ClientsCtx(ctx)
	for _, c := range list {
		if id, err := c.AddPinholeCtx(ctx, "", 0, to.String(), port, 6, uint32(life.Seconds())); err == nil {
			return func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				c.DeletePinholeCtx(ctx, id)
			}
		}
	}
	return nil
}
