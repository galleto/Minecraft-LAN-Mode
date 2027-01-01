package cookieremote

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Entry deja abierto el camino hasta un programa que ya escucha en este equipo.
// Por ahora solo por IPv6: es lo unico que no depende del modem ni de la compañia.
type Entry struct {
	hole  func() // quita el permiso del modem; nil si no lo dio
	asked time.Time
	mu    sync.Mutex
	addr  netip.Addr
	ended bool
	undo  []func()
	stop  context.CancelFunc
	done  chan struct{}
}

type EntryOptions struct {
	Port    int
	Life    time.Duration // como mucho; despues se cierra sola
	Wall    func(ctx context.Context) (func(), error)
	Changed func() // cambio la direccion o se cerro
}

var ErrNoV6 = idioma.Error("esta conexión no tiene IPv6")

var (
	look       = Look // las pruebas los sustituyen
	sourceV6   = func() (netip.Addr, bool) { a, vpn := source("udp6", v6Probe); return steady(a), vpn }
	pinhole    = openV6
	checkEvery = time.Minute
)

// El modem no acepta guardar un permiso mas de un dia: se renueva a la mitad.
const modemLife = 24 * time.Hour

// Open abre el camino. ctx solo limita la preparacion; despues manda Life o Close.
func Open(ctx context.Context, opts EntryOptions) (*Entry, error) {
	if opts.Port < 1024 || opts.Port > 65535 || opts.Life <= 0 {
		return nil, errors.New(idioma.T("opciones no válidas"))
	}
	r := look(ctx)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case r.VPN:
		return nil, ErrVPN
	case !r.V6.IsValid():
		return nil, ErrNoV6
	}
	e := &Entry{addr: r.V6, done: make(chan struct{})}
	if opts.Wall != nil {
		undo, err := opts.Wall(ctx)
		if err != nil {
			return nil, err
		}
		e.undo = append(e.undo, undo)
	}
	e.askModem(ctx, opts)
	if err := ctx.Err(); err != nil {
		e.cleanup()
		return nil, err
	}
	life, stop := context.WithTimeout(context.Background(), opts.Life)
	e.stop = stop
	go e.watch(life, opts)
	return e, nil
}

// askModem pide, o renueva, el paso en el modem. Muchos no lo entienden, y no hace falta en todos.
func (e *Entry) askModem(ctx context.Context, opts EntryOptions) {
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	old := e.hole
	e.hole, e.asked = pinhole(short, e.addr, uint16(opts.Port), min(opts.Life, modemLife)), time.Now()
	if old != nil {
		old()
	}
}

// watch sigue la direccion, que puede cambiar, y cierra al terminar.
func (e *Entry) watch(ctx context.Context, opts EntryOptions) {
	defer close(e.done)
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	tell := func() {
		if opts.Changed != nil {
			opts.Changed()
		}
	}
	for {
		select {
		case <-ctx.Done():
			e.cleanup()
			e.mu.Lock()
			e.ended = true
			e.mu.Unlock()
			tell()
			return
		case <-tick.C:
			now, vpn := sourceV6()
			if vpn || !public6(now) {
				continue // un corte de un momento no borra la ultima
			}
			e.mu.Lock()
			moved := now != e.addr
			e.addr = now
			e.mu.Unlock()
			if moved {
				tell()
			}
			if moved || e.hole != nil && time.Since(e.asked) > modemLife/2 {
				e.askModem(ctx, opts)
			}
		}
	}
}

func (e *Entry) cleanup() {
	if e.hole != nil {
		e.hole()
		e.hole = nil
	}
	for i := len(e.undo) - 1; i >= 0; i-- {
		e.undo[i]()
	}
	e.undo = nil
}

// Address es donde entran los de fuera; no es valida si ya se cerro.
func (e *Entry) Address() netip.Addr {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ended {
		return netip.Addr{}
	}
	return e.addr
}

// Close espera a que todo quede cerrado. Se puede llamar varias veces.
func (e *Entry) Close() {
	e.stop()
	<-e.done
}
