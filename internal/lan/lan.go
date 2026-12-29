// Package lan averigua la direccion del equipo en la red local.
package lan

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Addresses devuelve las IPv4 privadas; primero la de la red principal.
func Addresses() []string {
	primary := ""
	// Un "dial" UDP no envia nada: solo pregunta que interfaz se usaria.
	if c, err := net.Dial("udp4", "1.1.1.1:80"); err == nil {
		primary = c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
	}
	var out []string
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || isVirtual(i.Name) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
				continue
			}
			if ip := n.IP.String(); ip == primary {
				out = slices.Insert(out, 0, ip)
			} else {
				out = append(out, ip)
			}
		}
	}
	return out
}

func isVirtual(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(
		[]string{"docker", "veth", "br-", "virbr", "vmnet", "vboxnet", "vethernet", "tun", "utun", "wg"},
		func(p string) bool { return strings.HasPrefix(name, p) })
}

// PortBusy prueba conectando, no escuchando, para no provocar un aviso extra
// del firewall de Windows.
func PortBusy(port int) bool {
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}
