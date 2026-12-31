package doorman

import (
	"bytes"
	"crypto/aes"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func seal(s string) []byte {
	n := aes.BlockSize - len(s)%aes.BlockSize
	in := append([]byte(s), bytes.Repeat([]byte{byte(n)}, n)...)
	block, _ := aes.NewCipher(wifiKey[:])
	out := make([]byte, 32+len(in))
	for i := 0; i < len(in); i += aes.BlockSize {
		block.Encrypt(out[32+i:], in[i:])
	}
	return out
}

func TestWifi(t *testing.T) {
	bds, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer bds.Close()
	go func() {
		b := make([]byte, 65535)
		for {
			n, from, err := bds.ReadFromUDP(b)
			if err != nil {
				return
			}
			bds.WriteToUDP(append([]byte("eco"), b[:n]...), from)
		}
	}()
	knocks := make(chan string, 9)
	w, err := OpenWifi(0, func(name, xuid string) { knocks <- name + "/" + xuid })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	port := bds.LocalAddr().(*net.UDPAddr).Port
	tries := 0
	w.Find(func() int {
		if tries++; tries < 2 {
			return 0
		}
		return port
	})
	at := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: w.conn.LocalAddr().(*net.UDPAddr).Port}
	join := func() *net.UDPConn {
		c, err := net.DialUDP("udp4", nil, at)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	ask := func(c *net.UDPConn, say []byte) {
		t.Helper()
		b := make([]byte, 65535)
		for range 20 { // al principio no se sabe donde esta el servidor
			c.Write(say)
			c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			if n, err := c.Read(b); err == nil {
				if string(b[:n]) != "eco"+string(say) {
					t.Error("cambió lo que se manda")
				}
				return
			}
		}
		t.Fatal("no llegó al servidor")
	}
	ana, beto := join(), join()
	ask(ana, seal("¿hay alguien?"))
	ask(ana, []byte("basura"))
	if len(knocks) != 0 {
		t.Error("mirar no es querer entrar")
	}
	long := "a=fingerprint:sha-256 AA\r\n" + identity(`{"xname":"Ana 2","xid":"7"}`) + strings.Repeat("a=x\r\n", 400)
	ask(ana, seal(long))
	ask(ana, seal(long))
	ask(beto, seal("a=fingerprint:sha-256 BB\r\n"))
	if a, b := <-knocks, <-knocks; a != "Ana 2/7" || b != "/" || len(knocks) != 0 {
		t.Error(a, b, len(knocks))
	}
}

func TestUDPPort(t *testing.T) {
	if !CanWifi {
		t.Skip("todavía no en este sistema")
	}
	c, err := net.ListenUDP("udp", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	port := c.LocalAddr().(*net.UDPAddr).Port
	if got := UDPPort(os.Getpid(), 0); got != port {
		t.Error(got, port)
	}
	if got := UDPPort(os.Getpid(), port); got != 0 {
		t.Error("era el que no", got)
	}
}
