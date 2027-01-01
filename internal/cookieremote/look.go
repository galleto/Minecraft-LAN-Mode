// Package cookieremote averigua si alguien de fuera puede llegar a este equipo. No sabe
// nada de Minecraft ni usa servicios de terceros: solo pregunta a este equipo y al modem.
package cookieremote

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Modem es lo que se sabe de la conexion compartida de la casa (IPv4).
type Modem int

const (
	ModemSilent Modem = iota // no contesta: no se sabe
	ModemPublic              // la direccion es solo de esta casa
	ModemShared              // la compañia (u otro modem) la comparte: no se puede entrar
)

type Report struct {
	V6    netip.Addr // direccion propia de este equipo en internet; vacia si no tiene
	V4    netip.Addr // direccion en la red de casa
	Modem Modem
	VPN   bool // el trafico sale por una VPN, y la prueba no valdria

	wan  netip.Addr
	gate gate
}

// Possible es false solo cuando es seguro que no se puede.
func (r Report) Possible() bool { return r.V6.IsValid() || r.Modem != ModemShared }

// v6Probe solo sirve para saber por donde se saldria: no se le envia nada.
const v6Probe = "[2606:4700:4700::1111]:9"

// Look no abre ni cambia nada.
func Look(ctx context.Context) Report {
	var r Report
	var vpn4, vpn6 bool
	r.V4, vpn4 = source("udp4", "192.0.2.1:9")
	r.V6, vpn6 = source("udp6", v6Probe)
	r.VPN = vpn4 || vpn6
	if !public6(r.V6) || vpn6 {
		r.V6 = netip.Addr{}
	} else {
		r.V6 = steady(r.V6)
	}
	if !r.V4.IsValid() || vpn4 {
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r.gate, r.wan = findGate(ctx, r.V4)
	r.Modem = classify(r.wan)
	return r
}

// source es la direccion con la que se saldria hacia to. Un "dial" UDP no envia nada.
func source(network, to string) (addr netip.Addr, vpn bool) {
	c, err := net.Dial(network, to)
	if err != nil {
		return netip.Addr{}, false
	}
	defer c.Close()
	addr = c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap().WithZone("")
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(addr.AsSlice()) {
				return addr, tunnel(i)
			}
		}
	}
	return addr, false
}

func tunnel(i net.Interface) bool {
	name := strings.ToLower(i.Name)
	for _, p := range []string{"tun", "utun", "wg", "ppp", "tailscale", "zt", "proton", "nordlynx", "radmin", "hamachi", "wireguard"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return i.Flags&net.FlagPointToPoint != 0
}

func prefixes(list ...string) (out []netip.Prefix) {
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return
}

var (
	// Direcciones que otra casa no puede alcanzar aunque no sean "privadas".
	notPublic = prefixes("100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "0.0.0.0/8")
	oldV6     = prefixes("2001::/32", "2001:db8::/32", "2002::/16") // tuneles antiguos y ejemplos
)

func in(a netip.Addr, list []netip.Prefix) bool {
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func public4(a netip.Addr) bool {
	return a.Is4() && a.IsGlobalUnicast() && !a.IsPrivate() && !in(a, notPublic)
}

func public6(a netip.Addr) bool {
	return a.Is6() && !a.Is4In6() && a.IsGlobalUnicast() && !a.IsPrivate() && !in(a, oldV6)
}

func classify(wan netip.Addr) Modem {
	switch {
	case !wan.IsValid() || wan.IsUnspecified():
		return ModemSilent
	case public4(wan):
		return ModemPublic
	}
	return ModemShared
}

// both ejecuta las dos busquedas a la vez.
func both(a, b func()) {
	var wg sync.WaitGroup
	wg.Go(a)
	wg.Go(b)
	wg.Wait()
}
