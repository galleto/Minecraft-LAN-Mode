package cookieremote

import (
	"net"
	"net/netip"
)

// steady cambia una direccion de paso por la fija del mismo equipo. Windows y macOS salen a
// internet con una que cambian cada dia: la que guardo un amigo dejaria de servir.
func steady(a netip.Addr) netip.Addr {
	addrs, _ := net.InterfaceAddrs()
	var mine []netip.Addr
	for _, x := range addrs {
		if n, ok := x.(*net.IPNet); ok {
			if b, ok := netip.AddrFromSlice(n.IP); ok {
				mine = append(mine, b.Unmap())
			}
		}
	}
	return fixed(a, mine, passing())
}

// fixed elige, en la misma casa que a, una que no este de paso. Si no hay, deja a.
func fixed(a netip.Addr, mine []netip.Addr, pass map[netip.Addr]bool) netip.Addr {
	if !pass[a] {
		return a
	}
	home, err := a.Prefix(64)
	best := netip.Addr{}
	for _, b := range mine {
		if err == nil && home.Contains(b) && !pass[b] && (!best.IsValid() || b.Less(best)) {
			best = b
		}
	}
	if best.IsValid() {
		return best
	}
	return a
}
