package cookieremote

import (
	"context"
	"errors"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func fakeHome(t *testing.T, r Report) {
	oldLook, oldSource, oldEvery := look, sourceV6, checkEvery
	t.Cleanup(func() { look, sourceV6, checkEvery = oldLook, oldSource, oldEvery })
	look = func(context.Context) Report { return r }
	checkEvery = 20 * time.Millisecond
	sourceV6 = func() (netip.Addr, bool) { return r.V6, false }
}

func TestEntry(t *testing.T) {
	first, second := netip.MustParseAddr("2600::5"), netip.MustParseAddr("2600::6")
	fakeHome(t, Report{V6: first})
	sourceV6 = func() (netip.Addr, bool) { return second, false }
	var closed atomic.Int32
	changed := make(chan struct{}, 9)
	open := func(life time.Duration) *Entry {
		e, err := Open(context.Background(), EntryOptions{Port: 24565, Life: life, Changed: func() { changed <- struct{}{} },
			Wall: func(context.Context) (func(), error) { return func() { closed.Add(1) }, nil }})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := open(time.Hour)
	if e.Address() != first {
		t.Error(e.Address())
	}
	<-changed
	if e.Address() != second {
		t.Error("no siguió el cambio de dirección", e.Address())
	}
	e.Close()
	e.Close()
	if closed.Load() != 1 || e.Address().IsValid() {
		t.Error("no quedó cerrada", closed.Load(), e.Address())
	}
	e = open(30 * time.Millisecond) // se cierra sola
	<-e.done
	if closed.Load() != 2 || e.Address().IsValid() {
		t.Error("no se cerró al pasar el tiempo")
	}
	e.Close()
}

func TestEntryRefuses(t *testing.T) {
	wall := func(context.Context) (func(), error) { t.Error("no debía pedir permiso"); return func() {}, nil }
	for want, r := range map[error]Report{ErrNoV6: {}, ErrVPN: {VPN: true, V6: netip.MustParseAddr("2600::5")}} {
		fakeHome(t, r)
		if _, err := Open(context.Background(), EntryOptions{Port: 24565, Life: time.Hour, Wall: wall}); !errors.Is(err, want) {
			t.Error(want, err)
		}
	}
	fakeHome(t, Report{V6: netip.MustParseAddr("2600::5")})
	denied := errors.New("no")
	if _, err := Open(context.Background(), EntryOptions{Port: 24565, Life: time.Hour, Wall: func(context.Context) (func(), error) { return nil, denied }}); err != denied {
		t.Error(err)
	}
}
