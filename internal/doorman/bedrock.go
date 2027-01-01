package doorman

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const maxOffer = 64 << 10

// bedrock deja pasar todo sin cambiar nada y solo mira la tarjeta con la que se presenta el
// jugador: el servidor no dice a quien rechazo.
func (d *Doorman) bedrock(c net.Conn, in io.Reader, to int) {
	c.SetDeadline(time.Now().Add(briefly))
	if d.opts.Glance != nil {
		if look, asleep := d.opts.Glance(); asleep {
			br := bufio.NewReader(in)
			if b, err := br.Peek(4); err != nil {
				return
			} else if string(b) == "GET " { // solo mira
				if _, err := http.ReadRequest(br); err == nil {
					c.Write(look)
				}
				return
			}
			if !d.opts.Rouse() {
				return
			}
			c.SetDeadline(time.Now().Add(briefly))
			in = br
		}
	}
	p := &peek{told: d.opts.Knock}
	d.pass(c, to, nil, io.TeeReader(in, p))
	p.end()
}

type peek struct {
	buf  bytes.Buffer
	told func(name, xuid string)
}

func (p *peek) Write(b []byte) (int, error) {
	if p.told != nil && p.buf.Len()+len(b) <= maxOffer {
		p.buf.Write(b)
		if name, xuid, ok := card(p.buf.Bytes()); ok {
			p.told(name, xuid)
			p.told = nil
			p.buf = bytes.Buffer{}
		}
	}
	return len(b), nil
}

// end avisa tambien de quien quiso entrar sin enseñar su tarjeta.
func (p *peek) end() {
	if p.told == nil {
		return
	}
	if name, xuid, ok := offer(p.buf.Bytes()); ok {
		p.told(name, xuid)
	}
}

// offer es como card, y cuenta tambien a quien quiere entrar sin tarjeta.
func offer(b []byte) (name, xuid string, ok bool) {
	if name, xuid, ok = card(b); ok {
		return
	}
	return "", "", bytes.Contains(b, []byte("a=fingerprint:"))
}

var identityRE = regexp.MustCompile(`a=identity:([A-Za-z0-9+/_=-]+)(?:\\r|\\n|[\r\n;" ])`)

// card lee la tarjeta que Microsoft da a cada jugador. ok dice si venia alguna.
func card(b []byte) (name, xuid string, ok bool) {
	m := identityRE.FindSubmatch(b)
	if m == nil {
		return "", "", false
	}
	var outer struct{ Assertion string }
	var inner struct{ Token string }
	var who struct{ Xname, Xid string }
	if json.Unmarshal(decode(string(m[1])), &outer) != nil || json.Unmarshal([]byte(outer.Assertion), &inner) != nil {
		return "", "", true
	}
	if parts := strings.Split(inner.Token, "."); len(parts) == 3 {
		json.Unmarshal(decode(parts[1]), &who)
	}
	return who.Xname, who.Xid, true
}

func decode(s string) []byte {
	s = strings.NewReplacer("-", "+", "_", "/", "=", "").Replace(s)
	b, _ := base64.RawStdEncoding.DecodeString(s)
	return b
}
