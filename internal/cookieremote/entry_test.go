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
	oldLook, oldSource, oldEvery, oldHole := look, sourceV6, checkEvery, pinhole
	t.Cleanup(func() { look, sourceV6, checkEvery, pinhole = oldLook, oldSource, oldEvery, oldHole })
	pinhole = func(context.Context, netip.Addr, uint16, time.Duration) func() { return nil }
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

// Al cambiar la direccion se pide el paso para la nueva y se quita el de la anterior.
func TestEntryMovesHole(t *testing.T) {
	first, second := netip.MustParseAddr("2600::5"), netip.MustParseAddr("2600::6")
	fakeHome(t, Report{V6: first})
	sourceV6 = func() (netip.Addr, bool) { return second, false }
	holes := make(chan string, 9)
	pinhole = func(_ context.Context, a netip.Addr, _ uint16, life time.Duration) func() {
		if life > 24*time.Hour {
			t.Error("el módem no acepta tanto tiempo", life)
		}
		holes <- "+" + a.String()
		return func() { holes <- "-" + a.String() }
	}
	e, err := Open(context.Background(), EntryOptions{Port: 24565, Life: 900 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"+2600::5", "+2600::6", "-2600::5", "-2600::6"} {
		if i == 3 {
			e.Close()
		}
		if got := <-holes; got != want {
			t.Fatal(got, want)
		}
	}
}

func TestFixed(t *testing.T) {
	a := netip.MustParseAddr
	pass := map[netip.Addr]bool{a("2600::aaaa"): true, a("2600::bbbb"): true}
	mine := []netip.Addr{a("192.168.1.20"), a("fe80::1"), a("2600:1::1"), a("2600::bbbb"), a("2600::aaaa"), a("2600::7"), a("2600::5")}
	if got := fixed(a("2600::aaaa"), mine, pass); got != a("2600::5") {
		t.Error(got)
	}
	if got := fixed(a("2600::7"), mine, pass); got != a("2600::7") {
		t.Error("cambió una que ya era fija", got)
	}
	if got := fixed(a("2600::aaaa"), mine[:5], pass); got != a("2600::aaaa") {
		t.Error("sin otra, debe quedarse", got)
	}
	passing() // que no falle en ningun sistema
}
