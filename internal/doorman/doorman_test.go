package doorman

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

// server hace de Minecraft: guarda lo que recibe y contesta con ello.
func server(t *testing.T) int {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func open(t *testing.T, o Options) *Doorman {
	if l, err := net.Listen("tcp6", "[::1]:0"); err != nil { // como en las maquinas de GitHub
		t.Skip("sin IPv6 en este equipo: ", err)
	} else {
		l.Close()
	}
	d, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func dial(t *testing.T, d *Doorman) net.Conn {
	c, err := net.Dial("tcp6", net.JoinHostPort("::1", strconv.Itoa(d.l.Addr().(*net.TCPAddr).Port)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(5 * time.Second))
	return c
}

func str(s string) []byte { return append(appendVarint(nil, len(s)), s...) }
func frame(b []byte) []byte {
	b = append([]byte{0}, b...)
	return append(appendVarint(nil, len(b)), b...)
}

func greet(host, name string, next int) string {
	h := append(append(appendVarint(nil, 779), str(host)...), 0x63, 0xdd)
	out := string(frame(appendVarint(h, next)))
	if name != "" {
		out += string(frame(append(str(name), make([]byte, 16)...)))
	}
	return out
}

func answer(t *testing.T, d *Doorman, say string) string {
	c := dial(t, d)
	io.WriteString(c, say)
	c.(*net.TCPConn).CloseWrite()
	b, _ := io.ReadAll(c)
	return string(b)
}

func TestJavaDoor(t *testing.T) {
	d := open(t, Options{To: server(t), Check: func(name, key string, _ netip.Prefix) string {
		if key == "clave" && (name == "Ana" || name == "") {
			return ""
		}
		return "no pasas"
	}})
	for _, host := range []string{"clave.x.sslip.io", "CLAVE.x.sslip.io.", "clave.x.sslip.io\x00FML3\x00"} {
		if say := greet(host, "Ana", 2) + "lo que siga"; answer(t, d, say) != say {
			t.Errorf("%q no llegó igual al servidor", host)
		}
	}
	if say := greet("clave.x", "", 1); answer(t, d, say) != say {
		t.Error("con la clave se debe poder mirar el servidor")
	}
	for _, say := range []string{greet("x.sslip.io", "Ana", 2), greet("clave.x", "Admin", 2), greet("otra.x", "Ana", 3)} {
		if got := answer(t, d, say); !strings.Contains(got, `{"text":"no pasas"}`) || strings.Contains(got, "Ana") {
			t.Errorf("pasó o no explicó por qué: %q", got)
		}
	}
	for _, say := range []string{greet("x", "", 1), "GET / HTTP/1.1\r\n\r\n", "\xfe\x01", "\xff\xff\xff\xff\xff\xff", "\x00", string(frame([]byte{1, 255, 255, 255, 255, 15})), greet("clave.x", "Ana", 7), ""} {
		if got := answer(t, d, say); got != "" {
			t.Errorf("%q recibió %q", say, got)
		}
	}
}

func identity(claims string) string {
	token := "e30." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".firma"
	inner, _ := json.Marshal(map[string]string{"token": token, "fingerprints": "a..b"})
	outer, _ := json.Marshal(map[string]any{"assertion": string(inner), "idp": map[string]string{"domain": "x"}})
	return "a=identity:" + base64.StdEncoding.EncodeToString(outer) + "\r\n"
}

func TestHomeDoor(t *testing.T) {
	knocks := make(chan string, 9)
	d := open(t, Options{Home: true, To: server(t), Knock: func(n, _ string) { knocks <- n }})
	at := net.JoinHostPort("127.0.0.1", strconv.Itoa(d.l.Addr().(*net.TCPAddr).Port))
	for i := range 3 * perMinute { // toda la casa mirando la lista de servidores
		c, err := net.Dial("tcp4", at)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(c, "GET /")
		c.(*net.TCPConn).CloseWrite()
		if b, _ := io.ReadAll(c); string(b) != "GET /" {
			t.Fatalf("dejó de atender en la %d", i)
		}
		c.Close()
	}
	answer(t, d, "POST /\r\n\r\na=fingerprint:sha-256 AA\r\n")
	select {
	case name := <-knocks:
		if name != "" || len(knocks) != 0 {
			t.Error(name, len(knocks))
		}
	case <-time.After(5 * time.Second):
		t.Error("sin tarjeta también hay que avisar")
	}
}

func TestBedrockDoor(t *testing.T) {
	type who struct{ name, xuid string }
	knocks := make(chan who, 9)
	d := open(t, Options{To: server(t), Knock: func(n, x string) { knocks <- who{n, x} }})
	offer := func(claims string) string {
		return "POST /v1/join/5 HTTP/1.1\r\n\r\nv=0\r\na=fingerprint:sha-256 AA\r\n" + identity(claims) + "m=x\r\n"
	}
	for claims, want := range map[string]who{`{"xname":"Mi Hermana 2","xid":"77"}`: {"Mi Hermana 2", "77"}, `{"cpk":"x"}`: {}, `nada`: {}} {
		if say := offer(claims); answer(t, d, say) != say {
			t.Error("cambió lo que se manda")
		}
		if got := <-knocks; got != want {
			t.Errorf("%q: %+v", claims, got)
		}
	}
	c := dial(t, d) // partido en trozos
	say := offer(`{"xname":"Ana","xid":"1"}`)
	for i := 0; i < len(say); i += 97 {
		io.WriteString(c, say[i:min(i+97, len(say))])
		time.Sleep(time.Millisecond)
	}
	if got := <-knocks; got.name != "Ana" {
		t.Error(got)
	}
	answer(t, d, "GET /v1/join HTTP/1.1\r\n\r\n")
	if len(knocks) != 0 {
		t.Error("mirar el servidor no es querer entrar")
	}
}

func TestBothDoors(t *testing.T) {
	java, bedrock := 0, 0
	count := func(n *int) int {
		l, _ := net.Listen("tcp4", "127.0.0.1:0")
		t.Cleanup(func() { l.Close() })
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				b, _ := io.ReadAll(c)
				*n += len(b)
				c.Write([]byte("ok"))
				c.Close()
			}
		}()
		return l.Addr().(*net.TCPAddr).Port
	}
	d := open(t, Options{To: count(&java), Bedrock: count(&bedrock), Check: func(name, key string, _ netip.Prefix) string {
		if key == "clave" {
			return ""
		}
		return "no pasas"
	}})
	web := "GET /v1/join HTTP/1.1\r\n\r\n"
	if answer(t, d, web) != "ok" || java != 0 || bedrock != len(web) {
		t.Error("Bedrock no llegó a su sitio", java, bedrock)
	}
	long := greet("clave."+strings.Repeat("x", 0x47-13), "Ana", 2) // la longitud es una letra: "G"
	if long[0] != 'G' || answer(t, d, long) != "ok" || java != len(long) || bedrock != len(web) {
		t.Errorf("Java no llegó a su sitio %q %d %d", long[0], java, bedrock)
	}
	if got := answer(t, d, greet("x", "Ana", 2)); !strings.Contains(got, "no pasas") || java != len(long) {
		t.Error("entró sin permiso")
	}
}

func TestLimitsAndClose(t *testing.T) {
	d := open(t, Options{To: server(t)})
	c := dial(t, d)
	io.WriteString(c, greet("x", "Ana", 2))
	if b := bufio.NewReader(c); true {
		if _, err := b.ReadByte(); err != nil {
			t.Fatal(err)
		}
		done := make(chan bool)
		go func() { io.Copy(io.Discard, b); done <- true }()
		in := 0
		for range perMinute + 5 {
			if answer(t, d, greet("x", "", 1)) != "" {
				in++
			}
		}
		if in != perMinute-1 {
			t.Errorf("entraron %d", in)
		}
		began := time.Now()
		d.Close()
		<-done
		if time.Since(began) > 6*time.Second {
			t.Error("tardó en cerrar")
		}
	}
	if _, err := net.DialTimeout("tcp6", d.l.Addr().String(), time.Second); err == nil {
		t.Error("sigue abierta")
	}
}
