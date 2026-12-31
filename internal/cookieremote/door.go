package cookieremote

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Una prueba abre una pagina que no enseña nada del equipo. Si a alguien le abre desde
// otra casa, tambien podra entrar a un servidor.

const (
	maxVisitors = 32
	maxLife     = 30 * time.Minute
)

type Link struct {
	URL string
	V6  bool // solo abre a quien tambien tenga IPv6
}

type Status struct {
	Links   []Link
	Outside bool // alguien entro desde otra red
	V6, V4  bool // por donde
	Inside  bool // alguien la abrio, pero desde esta misma red
	Ended   bool
	Until   time.Time
}

type Options struct {
	Life time.Duration
	Page string // HTML que ve quien entra
	// Wall abre el firewall de este equipo y devuelve como cerrarlo. Puede ser nil.
	Wall    func(ctx context.Context, port int) (func(), error)
	Changed func()
}

type Test struct {
	opts   Options
	report Report
	token  string
	srv    *http.Server
	mu     sync.Mutex
	status Status
	undo   []func()
	once   sync.Once
	timer  *time.Timer
}

// Start abre la prueba. ctx solo limita la preparacion; despues manda Life o Close.
func Start(ctx context.Context, opts Options) (*Test, error) {
	if opts.Life <= 0 || opts.Life > maxLife {
		return nil, errors.New(idioma.T("duración no válida"))
	}
	// Se elige el puerto sin escuchar todavia: Windows preguntaria antes de tiempo.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	t := &Test{opts: opts, token: rand.Text()[:12]}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	fail := func(err error) (*Test, error) {
		l.Close()
		t.cleanup()
		return nil, err
	}
	if opts.Wall != nil {
		closeWall, err := opts.Wall(ctx, port)
		if err != nil {
			return fail(err)
		}
		t.undo = append(t.undo, closeWall)
	}
	if l, err = net.Listen("tcp", ":"+strconv.Itoa(port)); err != nil {
		return fail(err)
	}
	// Se mira otra vez: el firewall podia tapar la respuesta del modem.
	t.report = Look(ctx)
	if t.report.VPN {
		return fail(ErrVPN)
	}
	t.gates(ctx, uint16(port))
	if len(t.status.Links) == 0 {
		return fail(ErrNoWay)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	t.serve(l)
	return t, nil
}

var (
	ErrVPN   = idioma.Error("hay una VPN encendida")
	ErrNoWay = idioma.Error("no hay ningún camino que probar")
)

func (t *Test) gates(ctx context.Context, port uint16) {
	r := t.report
	if r.V6.IsValid() {
		short, cancel := context.WithTimeout(ctx, 5*time.Second)
		if c := openV6(short, r.V6, port, t.opts.Life+time.Minute); c != nil {
			t.undo = append(t.undo, c)
		}
		cancel()
		t.addLink(r.V6, port)
	}
	if r.Modem == ModemPublic && r.gate != nil {
		if err := r.gate.open(ctx, r.V4, port, t.opts.Life+time.Minute); err == nil {
			t.undo = append(t.undo, func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				r.gate.close(ctx, port)
			})
			t.addLink(r.wan, port)
		}
	}
}

func (t *Test) addLink(a netip.Addr, port uint16) {
	host := net.JoinHostPort(a.String(), strconv.Itoa(int(port)))
	t.status.Links = append(t.status.Links, Link{URL: "http://" + host + "/" + t.token, V6: a.Is6()})
}

func (t *Test) serve(l net.Listener) {
	t.status.Until = time.Now().Add(t.opts.Life)
	t.srv = &http.Server{Handler: t, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second,
		MaxHeaderBytes: 8 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	t.srv.SetKeepAlivesEnabled(false)
	t.mu.Lock()
	t.timer = time.AfterFunc(t.opts.Life, t.Close)
	t.mu.Unlock()
	go t.srv.Serve(&limited{Listener: l, free: make(chan struct{}, maxVisitors)})
}

func (t *Test) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/"+t.token || r.Method != http.MethodGet && r.Method != http.MethodHead {
		panic(http.ErrAbortHandler) // sin el codigo no se contesta nada
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	io.WriteString(w, t.opts.Page)
	if from, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		t.visit(from.Addr().Unmap().WithZone(""))
	}
}

func (t *Test) visit(from netip.Addr) {
	t.mu.Lock()
	if t.report.outside(from) {
		t.status.Outside = true
		t.status.V6 = t.status.V6 || from.Is6()
		t.status.V4 = t.status.V4 || from.Is4()
	} else {
		t.status.Inside = true
	}
	t.mu.Unlock()
	t.changed()
}

// outside distingue otra casa de alguien en el mismo WiFi.
func (r Report) outside(from netip.Addr) bool {
	if from.IsLoopback() || from.IsPrivate() || from.IsLinkLocalUnicast() || from == r.wan || from == r.V6 {
		return false
	}
	if from.Is6() && r.V6.IsValid() {
		p, _ := r.V6.Prefix(64)
		return !p.Contains(from)
	}
	return true
}

func (t *Test) changed() {
	if t.opts.Changed != nil {
		t.opts.Changed()
	}
}

func (t *Test) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

// Close cierra la pagina, el modem y el firewall. Se puede llamar varias veces.
func (t *Test) Close() {
	t.once.Do(func() {
		t.mu.Lock()
		timer := t.timer
		t.mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		if t.srv != nil {
			t.srv.Close()
		}
		t.cleanup()
		t.mu.Lock()
		t.status.Ended = true
		t.mu.Unlock()
		t.changed()
	})
}

func (t *Test) cleanup() {
	for i := len(t.undo) - 1; i >= 0; i-- {
		t.undo[i]()
	}
	t.undo = nil
}

// limited cierra las conexiones que sobran en vez de acumularlas.
type limited struct {
	net.Listener
	free chan struct{}
}

func (l *limited) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case l.free <- struct{}{}:
			return &visitor{Conn: c, done: func() { <-l.free }}, nil
		default:
			c.Close()
		}
	}
}

type visitor struct {
	net.Conn
	once sync.Once
	done func()
}

func (v *visitor) Close() error {
	v.once.Do(v.done)
	return v.Conn.Close()
}
