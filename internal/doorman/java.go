package doorman

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

var errOdd = idioma.Error("no habla como Minecraft")

// java lee la presentacion: a que direccion llama y, si quiere entrar, su nombre.
func (d *Doorman) java(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(hello))
	in := bufio.NewReader(c)
	if d.opts.Bedrock != 0 { // Bedrock saluda como una pagina web; Java siempre lleva ahi un cero
		if b, err := in.Peek(2); err != nil {
			return
		} else if upper(b[0]) && upper(b[1]) {
			d.bedrock(c, in, d.opts.Bedrock)
			return
		}
	}
	var said bytes.Buffer // se repite tal cual al servidor
	r := io.TeeReader(in, &said)

	host, proto, next, err := handshake(r)
	if err != nil {
		return
	}
	name := ""
	if next != 1 { // 1 es mirar la lista de servidores
		if name, err = login(r); err != nil {
			return
		}
	}
	if d.opts.Check != nil {
		if why := d.opts.Check(name, keyOf(host), homeOf(c)); why != "" {
			if next != 1 {
				refuse(c, why)
			}
			return
		}
	}
	if d.opts.Asleep != nil {
		if say := d.opts.Asleep(name); say != "" {
			if next == 1 {
				sign(c, in, proto, say)
			} else {
				refuse(c, say)
			}
			return
		}
	}
	c.SetReadDeadline(time.Time{})
	d.pass(c, 0, said.Bytes(), in)
}

func upper(b byte) bool { return b >= 'A' && b <= 'Z' }

// keyOf es la primera parte de la direccion. Forge le añade cosas detras de un cero.
func keyOf(host string) string {
	host, _, _ = strings.Cut(host, "\x00")
	key, _, _ := strings.Cut(host, ".")
	return strings.ToLower(key)
}

func handshake(r io.Reader) (host string, proto, next int, err error) {
	p, err := packet(r, 2048)
	if err != nil {
		return "", 0, 0, err
	}
	if proto, err = varint(p); err != nil { // version del juego
		return "", 0, 0, err
	}
	if host, err = text(p, 1024); err != nil {
		return "", 0, 0, err
	}
	p.Next(2) // puerto
	next, err = varint(p)
	if err == nil && (next < 1 || next > 3) {
		err = errOdd
	}
	return host, proto, next, err
}

func login(r io.Reader) (string, error) {
	p, err := packet(r, 8192) // en la 1.19 lleva tambien una firma
	if err != nil {
		return "", err
	}
	name, err := text(p, 64)
	if err == nil && name == "" {
		err = errOdd
	}
	return name, err
}

// packet lee un mensaje de los primeros, que siempre llevan el numero 0.
func packet(r io.Reader, limit int) (*bytes.Buffer, error) {
	n, err := varint(r)
	if err != nil {
		return nil, err
	}
	if n < 1 || n > limit {
		return nil, errOdd
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	p := bytes.NewBuffer(b)
	if id, err := varint(p); err != nil || id != 0 {
		return nil, errOdd
	}
	return p, nil
}

func varint(r io.Reader) (int, error) {
	var n uint32
	var b [1]byte
	for i := range 5 {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		n |= uint32(b[0]&0x7f) << (7 * i)
		if b[0] < 0x80 {
			return int(int32(n)), nil
		}
	}
	return 0, errOdd
}

func text(p *bytes.Buffer, limit int) (string, error) {
	n, err := varint(p)
	if err != nil {
		return "", err
	}
	if n < 0 || n > limit || n > p.Len() {
		return "", errOdd
	}
	s := string(p.Next(n))
	if !utf8.ValidString(s) {
		return "", errOdd
	}
	return s, nil
}

func appendVarint(b []byte, n int) []byte {
	for u := uint32(n); ; u >>= 7 {
		if u < 0x80 {
			return append(b, byte(u))
		}
		b = append(b, byte(u)|0x80)
	}
}

// sign es lo que se ve en la lista de servidores mientras el de verdad duerme.
func sign(c net.Conn, in io.Reader, proto int, say string) {
	if _, err := packet(in, 16); err != nil {
		return
	}
	msg, _ := json.Marshal(map[string]any{
		"version":     map[string]any{"name": "CraftEnCasa", "protocol": proto}, // la suya: que no lo vea como incompatible
		"players":     map[string]int{"max": 0, "online": 0},
		"description": map[string]string{"text": say},
	})
	body := append(appendVarint([]byte{0}, len(msg)), msg...)
	c.SetDeadline(time.Now().Add(hello))
	c.Write(append(appendVarint(nil, len(body)), body...))
	ping := make([]byte, 10) // 9, 1 y la hora: se devuelve igual
	if _, err := io.ReadFull(in, ping); err == nil && ping[0] == 9 && ping[1] == 1 {
		c.Write(ping)
	}
}

// refuse le dice al amigo, dentro de su Minecraft, por que no entro.
func refuse(c net.Conn, why string) {
	msg, _ := json.Marshal(map[string]string{"text": why})
	body := append(appendVarint([]byte{0}, len(msg)), msg...)
	c.SetDeadline(time.Now().Add(2 * time.Second))
	c.Write(append(appendVarint(nil, len(body)), body...))
	c.(*net.TCPConn).CloseWrite()
	io.Copy(io.Discard, io.LimitReader(c, 1<<16)) // cerrar de golpe podria borrar el mensaje
}
