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
	sourceV6   = func() (netip.Addr, bool) { return source("udp6", v6Probe) }
	checkEvery = time.Minute
)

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
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	if undo := openV6(short, r.V6, uint16(opts.Port), opts.Life); undo != nil {
		e.undo = append(e.undo, undo)
	}
	cancel()
	if err := ctx.Err(); err != nil {
		e.cleanup()
		return nil, err
	}
	life, stop := context.WithTimeout(context.Background(), opts.Life)
	e.stop = stop
	go e.watch(life, opts.Changed)
	return e, nil
}

// watch sigue la direccion, que puede cambiar, y cierra al terminar.
func (e *Entry) watch(ctx context.Context, changed func()) {
	defer close(e.done)
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	tell := func() {
		if changed != nil {
			changed()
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
		}
	}
}

func (e *Entry) cleanup() {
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
