//go:build !windows

package core

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
)

// Java de verdad detras del portero: LANMODE_REAL_FAR es la carpeta de datos (puede traer ya
// java/), LANMODE_TYPE el tipo y LANMODE_VERSION la version. Se entra por ::1, sin internet.
func TestRealFar(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_FAR")
	if data == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_FAR=carpeta")
	}
	old := openEntry
	defer func() { openEntry = old }()
	openEntry = func(context.Context, cookieremote.EntryOptions) (farEntry, error) {
		e := &fakeEntry{}
		e.open.Store(true)
		return e, nil
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	set := DefaultSettings()
	set.RAMMB, set.Port, set.WorldType, set.Remote, set.View = 1280, a.FreePort(), "flat", true, 4
	if p, err := strconv.Atoi(os.Getenv("LANMODE_PORT")); err == nil {
		set.Port = p
	}
	set.Bedrock, set.BedrockPort = os.Getenv("LANMODE_BEDROCK") != "", set.Port+500
	s, err := a.Create(CreateOptions{Settings: set, Provider: os.Getenv("LANMODE_TYPE"), Version: os.Getenv("LANMODE_VERSION"), AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	s.profile.FarPort = set.Port + 1000 // varias pruebas a la vez
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	for s.Snapshot().State != Running {
		if s.Snapshot().State == Stopped || time.Since(began) > 5*time.Minute {
			log, _ := s.LogSince(0)
			t.Fatal(s.Snapshot().Err, strings.Join(log[max(0, len(log)-20):], "\n"))
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Log("encendido a los", time.Since(began).Round(time.Second))
	if c, err := net.DialTimeout("tcp6", net.JoinHostPort("::1", strconv.Itoa(set.Port)), time.Second); err == nil {
		c.Close()
		t.Error("el servidor atiende por IPv6 sin pasar por el portero")
	}
	if err := s.OpenFar(nil); err != nil {
		t.Fatal(err)
	}
	far, home := net.JoinHostPort("::1", strconv.Itoa(s.Snapshot().FarPort)), net.JoinHostPort("127.0.0.1", strconv.Itoa(set.Port))
	if set.Bedrock { // por la misma entrada, con otra forma de saludar
		r, err := http.Get("http://" + far + "/v1/join")
		if err != nil {
			t.Error("Bedrock no llega a Geyser: ", err)
		} else {
			b, _ := io.ReadAll(r.Body)
			r.Body.Close()
			t.Logf("Geyser: %s %.80q", r.Status, b)
		}
	}
	proto := 0
	for i := 0; proto == 0 && i < 20; i++ { // recien encendido aun no contesta
		time.Sleep(500 * time.Millisecond)
		proto = protocol(t, home)
	}
	if got := join(t, far, "x.sslip.io", "Ana", proto); !strings.Contains(got, "Todavía no estás") {
		t.Error("sin dirección personal: ", got)
	}
	if got := join(t, home, "localhost", "Host", proto); !strings.Contains(got, "not_whitelisted") && !strings.Contains(got, "white-listed") {
		t.Error("desde casa sin estar en la lista: ", got)
	}
	time.Sleep(time.Second)
	if got := strings.Join(names(s), ","); got != "Ana,Host" {
		t.Errorf("avisos: %q", got)
	}
	for _, n := range []string{"Ana", "Host"} {
		if err := s.Player(WhitelistAdd, n); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(time.Second)
	if _, err := s.FriendInvite("Ana"); err != nil {
		t.Fatal(err)
	}
	key := s.profile.Keys["Ana"]
	if got := join(t, far, key+".x.sslip.io", "Ana", proto); got != "entra" {
		t.Error("con su dirección: ", got)
	}
	if got := join(t, far, key+".x.sslip.io", "Host", proto); !strings.Contains(got, "solo para Ana") {
		t.Error("usando el nombre de otro: ", got)
	}
	if got := join(t, home, "localhost", "Host", proto); got != "entra" {
		t.Error("desde casa: ", got)
	}
	s.CloseFar()
	if c, err := net.DialTimeout("tcp6", far, time.Second); err == nil {
		c.Close()
		t.Error("la entrada sigue abierta")
	}
	s.Stop()
	<-s.idle()
	if err := s.Snapshot().Err; err != nil {
		t.Error(err)
	}
}

func vi(n int) (b []byte) {
	for u := uint32(n); ; u >>= 7 {
		if u < 0x80 {
			return append(b, byte(u))
		}
		b = append(b, byte(u)|0x80)
	}
}

func readVi(r io.Reader) (n int) {
	b := []byte{0x80}
	for i := 0; b[0] >= 0x80 && i < 5; i++ {
		if _, err := io.ReadFull(r, b); err != nil {
			return -1
		}
		n |= int(b[0]&0x7f) << (7 * i)
	}
	return n
}

func send(c net.Conn, body []byte) { c.Write(append(vi(len(body)), body...)) }

func hello(t *testing.T, at, host string, proto, next int) net.Conn {
	c, err := net.DialTimeout("tcp", at, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(15 * time.Second))
	b := append(append([]byte{0}, vi(proto)...), vi(len(host))...)
	b = append(append(b, host...), 0x63, 0xdd)
	send(c, append(b, vi(next)...))
	return c
}

func protocol(t *testing.T, at string) int {
	c := hello(t, at, "localhost", 779, 1)
	defer c.Close()
	send(c, []byte{0})
	b := make([]byte, max(0, readVi(c)))
	io.ReadFull(c, b)
	var st struct{ Version struct{ Protocol int } }
	if i := strings.IndexByte(string(b), '{'); i < 0 || json.Unmarshal(b[i:], &st) != nil {
		return 0
	}
	return st.Version.Protocol
}

// join dice "entra" si el servidor acepta al jugador, o por que no.
func join(t *testing.T, at, host, name string, proto int) string {
	c := hello(t, at, host, proto, 2)
	defer c.Close()
	b := append(append([]byte{0}, vi(len(name))...), name...)
	send(c, append(b, make([]byte, 16)...))
	squeezed := false
	for range 6 {
		n := readVi(c)
		if n < 1 || n > 1<<20 {
			return "se cortó"
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(c, p); err != nil {
			return err.Error()
		}
		if squeezed && len(p) > 1 && p[0] == 0 { // tamaño 0: va sin comprimir
			p = p[1:]
		}
		if len(p) == 0 {
			return "vacío"
		}
		switch p[0] {
		case 0:
			return string(p)
		case 2:
			return "entra"
		case 3:
			squeezed = true
		case 4: // un mod pregunta algo: no se sabe
			id := readVi(strings.NewReader(string(p[1:])))
			r := append(append([]byte{2}, vi(id)...), 0)
			if squeezed {
				r = append([]byte{0}, r...)
			}
			send(c, r)
		}
	}
	return "sin respuesta"
}
