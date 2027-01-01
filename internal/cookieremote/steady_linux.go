package cookieremote

import (
	"encoding/hex"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// passing son las direcciones temporales, caducadas o sin confirmar.
func passing() map[netip.Addr]bool {
	b, _ := os.ReadFile("/proc/net/if_inet6")
	return passingIn(string(b))
}

func passingIn(table string) map[netip.Addr]bool {
	const temporary, dadFailed, deprecated, tentative = 0x01, 0x08, 0x20, 0x40
	out := map[netip.Addr]bool{}
	for l := range strings.Lines(table) {
		f := strings.Fields(l)
		if len(f) < 5 {
			continue
		}
		raw, err := hex.DecodeString(f[0])
		flags, err2 := strconv.ParseUint(f[4], 16, 32)
		if a, ok := netip.AddrFromSlice(raw); ok && err == nil && err2 == nil && flags&(temporary|dadFailed|deprecated|tentative) != 0 {
			out[a] = true
		}
	}
	return out
}
