package cookieremote

import (
	"net/netip"
	"os/exec"
	"strings"
)

// passing son las direcciones temporales, caducadas o sin confirmar.
func passing() map[netip.Addr]bool {
	out := map[netip.Addr]bool{}
	b, _ := exec.Command("/sbin/ifconfig").Output()
	for l := range strings.Lines(string(b)) {
		f := strings.Fields(l)
		if len(f) < 2 || f[0] != "inet6" {
			continue
		}
		a, err := netip.ParseAddr(f[1])
		if err != nil {
			continue
		}
		for _, w := range f[2:] {
			if w == "temporary" || w == "deprecated" || w == "tentative" || w == "duplicated" || w == "detached" {
				out[a.WithZone("")] = true
			}
		}
	}
	return out
}
