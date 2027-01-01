package cookieremote

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// passing son las direcciones temporales, caducadas o sin confirmar.
func passing() map[netip.Addr]bool {
	const random, preferred = 5, 4 // IpSuffixOriginRandom, IpDadStatePreferred
	out := map[netip.Addr]bool{}
	size := uint32(16 << 10)
	for range 4 {
		b := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET6, 0, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return out
		}
		for i := first; i != nil; i = i.Next {
			for u := i.FirstUnicastAddress; u != nil; u = u.Next {
				if a, ok := netip.AddrFromSlice(u.Address.IP()); ok && (u.SuffixOrigin == random || u.DadState != preferred) {
					out[a] = true
				}
			}
		}
		return out
	}
	return out
}
