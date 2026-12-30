// Package lan averigua la direccion del equipo en la red local.
package lan

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

type network struct {
	iface net.Interface
	ip    net.IP
	mask  net.IPMask
}

// networks son las redes locales del equipo; primero la principal.
func networks() []network {
	primary := ""
	// Un "dial" UDP no envia nada: solo pregunta que interfaz se usaria.
	if c, err := net.Dial("udp4", "1.1.1.1:80"); err == nil {
		primary = c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
	}
	var out []network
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
			x := network{i, n.IP.To4(), n.Mask}
			if n.IP.String() == primary {
				out = slices.Insert(out, 0, x)
			} else {
				out = append(out, x)
			}
		}
	}
	return out
}

// Addresses devuelve las IPv4 privadas; primero la de la red principal.
func Addresses() []string {
	var out []string
	for _, n := range networks() {
		out = append(out, n.ip.String())
	}
	return out
}

// Main devuelve la red principal, como 192.168.1.0/24, y su interfaz. Sin red, "".
func Main() (subnet, iface string) {
	n := networks()
	if len(n) == 0 {
		return "", ""
	}
	return (&net.IPNet{IP: n[0].ip.Mask(n[0].mask), Mask: n[0].mask}).String(), n[0].iface.Name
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

// UDPBusy usa solo la direccion del propio equipo, que tampoco provoca ese aviso.
func UDPBusy(port int) bool {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return true
	}
	c.Close()
	return false
}
