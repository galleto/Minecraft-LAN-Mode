// Package doorman es el portero de un servidor a distancia: lo unico que se ve desde internet.
// El servidor de Minecraft se queda detras, solo para este equipo y la red de la casa.
package doorman

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxConns  = 100              // a la vez, entre todos
	perMinute = 40               // conexiones de una misma casa de fuera
	atHome    = 1200             // y de la propia, donde el juego pregunta a cada rato
	hello     = 10 * time.Second // para presentarse
	briefly   = time.Minute      // en Bedrock el juego va por otro lado: esto es solo el saludo
)

type Options struct {
	Port    int // donde escucha, solo por IPv6 si no es Home
	To      int // puerto del servidor en este equipo
	Bedrock int // en un servidor de Java: puerto por el que tambien atiende a los de Bedrock, o 0

	Home bool // atiende a la red de la casa: tambien por IPv4 y sin tanto limite
	V4   bool // con Home: solo por IPv4, por donde no se llega desde internet

	// Con el servidor dormido. Asleep es lo que se contesta a los de Java, o "" si esta despierto;
	// name es como en Check. Glance es lo que ven los de Bedrock que solo miran, y si duerme.
	// Rouse lo despierta y dice si ya se puede pasar. nil: nunca duerme.
	Asleep func(name string) string
	Glance func() ([]byte, bool)
	Rouse  func() bool

	// Java con cuentas no premium. name es como dice llamarse, o "" si solo mira la lista de
	// servidores; key, la primera parte de la direccion que escribio, y home, la casa desde la
	// que llama. Devuelve por que no pasa; "" si pasa. Con nil decide el servidor.
	Check func(name, key string, home netip.Prefix) string

	// Bedrock: quien llamo a la puerta. name es "" si no se pudo leer. Lo que dice no esta
	// comprobado: sirve para avisar, y quien decide es el servidor.
	Knock func(name, xuid string)
}

type Doorman struct {
	opts Options
	to   atomic.Int64
	l    net.Listener

	limit int // conexiones por minuto de una misma casa

	mu    sync.Mutex
	shut  bool
	conns map[net.Conn]bool
	rate  map[netip.Prefix]int
	mine  map[int]bool // puertos con los que habla con el servidor
	since time.Time
	wg    sync.WaitGroup
}

func Open(opts Options) (*Doorman, error) {
	network, limit := "tcp6", perMinute
	if opts.Home {
		network, limit = "tcp", atHome
		if opts.V4 {
			network = "tcp4"
		}
	}
	l, err := net.Listen(network, net.JoinHostPort("", strconv.Itoa(opts.Port)))
	if err != nil {
		return nil, err
	}
	d := &Doorman{opts: opts, l: l, limit: limit, conns: map[net.Conn]bool{}, rate: map[netip.Prefix]int{}, mine: map[int]bool{}}
	d.SetTo(opts.To)
	d.wg.Add(1)
	go d.accept()
	return d, nil
}

// SetTo cambia el puerto del servidor, que al despertar puede ser otro.
func (d *Doorman) SetTo(port int) { d.to.Store(int64(port)) }

// Close cierra la puerta y saca a quien este pasando por ella.
func (d *Doorman) Close() {
	d.l.Close()
	d.mu.Lock()
	d.shut = true
	for c := range d.conns {
		c.Close()
	}
	d.mu.Unlock()
	d.wg.Wait()
}

// Retire deja de atender, pero antes de cerrar termina de contestar a quien ya estaba.
func (d *Doorman) Retire() {
	d.l.Close()
	done := make(chan struct{})
	go func() { d.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
	d.Close()
}

func (d *Doorman) accept() {
	defer d.wg.Done()
	for {
		c, err := d.l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if !d.enter(c) {
			c.Close()
			continue
		}
		go func() {
			defer d.leave(c)
			if d.opts.Knock != nil {
				d.bedrock(c, c, 0)
			} else {
				d.java(c)
			}
		}()
	}
}

// homeOf es de que casa viene: en IPv6 cada una tiene su propio grupo de direcciones.
func homeOf(c net.Conn) netip.Prefix {
	a, err := netip.ParseAddrPort(c.RemoteAddr().String())
	if err != nil {
		return netip.Prefix{}
	}
	home, _ := a.Addr().WithZone("").Prefix(64)
	return home
}

// enter limita cuantos entran a la vez y cuantas veces insiste una misma casa.
func (d *Doorman) enter(c net.Conn) bool {
	home := homeOf(c)
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.since) > time.Minute {
		clear(d.rate)
		d.since = time.Now()
	}
	if d.shut || len(d.conns) >= maxConns || d.rate[home] >= d.limit {
		return false
	}
	d.rate[home]++
	d.conns[c] = true
	d.wg.Add(1)
	return true
}

func (d *Doorman) leave(c net.Conn) {
	c.Close()
	d.mu.Lock()
	delete(d.conns, c)
	d.mu.Unlock()
	d.wg.Done()
}

// Brought dice si esa conexion, que el servidor ve llegar de este equipo, es de alguien de lejos.
func (d *Doorman) Brought(port int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.mine[port]
}

func (d *Doorman) mark(port int, on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if on {
		d.mine[port] = true
	} else {
		delete(d.mine, port)
	}
}

// pass une al amigo con el servidor. to es 0 para el de siempre; first, lo que ya se leyo de el.
func (d *Doorman) pass(c net.Conn, to int, first []byte, rest io.Reader) {
	if to == 0 {
		to = int(d.to.Load())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := new(net.Dialer).DialContext(ctx, "tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(to)))
	if err != nil {
		return
	}
	port := s.LocalAddr().(*net.TCPAddr).Port
	d.mark(port, true)
	defer time.AfterFunc(time.Minute, func() { d.mark(port, false) }) // el servidor lo menciona al despedirse
	defer s.Close()
	done := make(chan bool)
	copyTo := func(to net.Conn, from io.Reader) {
		io.Copy(to, from)
		to.(*net.TCPConn).CloseWrite()
		// Si uno ya termino, al otro le queda un momento para despedirse.
		soon := time.Now().Add(5 * time.Second)
		c.SetReadDeadline(soon)
		s.SetReadDeadline(soon)
		done <- true
	}
	go copyTo(s, io.MultiReader(bytes.NewReader(first), rest))
	go copyTo(c, s)
	<-done
	<-done
}
