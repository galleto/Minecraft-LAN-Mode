package lan

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"golang.org/x/net/ipv4"
)

// Minecraft escucha aqui para enseñar los mundos abiertos en la red.
var announceAddr = &net.UDPAddr{IP: net.IPv4(224, 0, 2, 60), Port: 4445}

const announceEvery = 1500 * time.Millisecond

// Announce anuncia el servidor en la red local hasta que ctx termine. El alcance es
// solo esa red: el paquete sale con TTL 1 y ningun router lo reenvia.
func Announce(ctx context.Context, name string, port int) {
	msg := message(name, port)
	tick := time.NewTicker(announceEvery)
	defer tick.Stop()
	var conns []*ipv4.PacketConn
	closeAll := func() {
		for _, c := range conns {
			c.Close()
		}
		conns = nil
	}
	defer closeAll()
	for i := 0; ; i++ {
		if i%10 == 0 { // la red puede cambiar mientras se juega
			closeAll()
			for _, n := range networks() {
				if c, err := sender(n); err == nil {
					conns = append(conns, c)
				}
			}
		}
		for _, c := range conns {
			// Un fallo suelto no importa: se repite enseguida y la IP siempre sirve.
			c.WriteTo(msg, nil, announceAddr)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func message(name string, port int) []byte {
	// Unos corchetes en el nombre romperian el formato.
	name = strings.NewReplacer("[", "(", "]", ")", "\n", " ").Replace(name)
	return fmt.Appendf(nil, "[MOTD]%s[/MOTD][AD]%d[/AD]", name, port)
}

func sender(n network) (*ipv4.PacketConn, error) {
	// El juego usa como direccion la de origen: tiene que ser la de esta red.
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: n.ip})
	if err != nil {
		return nil, err
	}
	p := ipv4.NewPacketConn(c)
	if err := p.SetMulticastInterface(&n.iface); err != nil {
		p.Close()
		return nil, err
	}
	p.SetMulticastTTL(1)
	p.SetMulticastLoopback(true) // tambien lo ve quien juega en este equipo
	return p, nil
}
