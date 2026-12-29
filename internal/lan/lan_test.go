package lan

import (
	"context"
	"net"
	"os"
	"testing"
	"time"
)

func TestMessage(t *testing.T) {
	if got := string(message("Casa [de] Ñandú", 25566)); got != "[MOTD]Casa (de) Ñandú[/MOTD][AD]25566[/AD]" {
		t.Error(got)
	}
}

// Escucha como el juego. Usa la red de verdad, asi que solo con LANMODE_LAN=1.
func TestAnnounce(t *testing.T) {
	if os.Getenv("LANMODE_LAN") == "" {
		t.Skip("usa la red: LANMODE_LAN=1")
	}
	subnet, name := Main()
	iface, err := net.InterfaceByName(name)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.ListenMulticastUDP("udp4", iface, announceAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { Announce(ctx, "Prueba", 25565); close(done) }()
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 1024)
	for range 2 {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s desde %s (%s, red %s)", buf[:n], from.IP, name, subnet)
		if string(buf[:n]) != "[MOTD]Prueba[/MOTD][AD]25565[/AD]" || from.IP.String() != Addresses()[0] {
			t.Error("anuncio incorrecto")
		}
	}
	cancel()
	<-done
}
