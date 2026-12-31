package cookieremote

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	for s, want := range map[string]Modem{
		"8.8.8.8": ModemPublic, "187.1.2.3": ModemPublic,
		"100.64.0.1": ModemShared, "100.127.255.1": ModemShared, "10.1.2.3": ModemShared, "192.168.0.5": ModemShared, "172.20.0.1": ModemShared,
		"0.0.0.0": ModemSilent, "100.128.0.1": ModemPublic,
	} {
		if got := classify(netip.MustParseAddr(s)); got != want {
			t.Errorf("%s: %d", s, got)
		}
	}
	if classify(netip.Addr{}) != ModemSilent {
		t.Error("sin respuesta no se sabe")
	}
	for s, want := range map[string]bool{"2803:1::1": true, "fd00::1": false, "fe80::1": false, "2001:0:1::1": false, "2002::1": false, "::1": false, "::ffff:8.8.8.8": false} {
		if public6(netip.MustParseAddr(s)) != want {
			t.Error(s)
		}
	}
}

func TestPossible(t *testing.T) {
	v6 := netip.MustParseAddr("2806:db8::1")
	for i, c := range []struct {
		r    Report
		want bool
	}{{Report{}, true}, {Report{Modem: ModemShared}, false}, {Report{Modem: ModemShared, V6: v6}, true}, {Report{Modem: ModemPublic}, true}} {
		if c.r.Possible() != c.want {
			t.Error("caso", i)
		}
	}
}

func TestOutside(t *testing.T) {
	r := Report{V6: netip.MustParseAddr("2806:1:2:3::5"), wan: netip.MustParseAddr("187.1.2.3")}
	for s, want := range map[string]bool{"192.168.1.9": false, "127.0.0.1": false, "187.1.2.3": false, "189.9.9.9": true,
		"2806:1:2:3::77": false, "2806:1:2:4::77": true, "2806:1:2:3::5": false, "fe80::1": false} {
		if r.outside(netip.MustParseAddr(s)) != want {
			t.Error(s)
		}
	}
}

func door(t *testing.T, life time.Duration) (*Test, string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	x := &Test{opts: Options{Life: life, Page: "<p>hola"}, token: "abc"}
	x.serve(l)
	t.Cleanup(x.Close)
	return x, "http://" + l.Addr().String()
}

func TestDoor(t *testing.T) {
	x, at := door(t, time.Minute)
	for _, bad := range []string{"/", "/abd", "/abc/x"} {
		if r, err := http.Get(at + bad); err == nil {
			t.Errorf("%s contestó %s", bad, r.Status)
		}
	}
	if s := x.Status(); s.Inside || s.Outside {
		t.Error("sin el código no cuenta")
	}
	r, err := http.Get(at + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !strings.Contains(string(b), "hola") || r.Header.Get("Server") != "" {
		t.Error(string(b), r.Header)
	}
	for range 100 { // la visita se apunta despues de contestar
		if x.Status().Inside {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s := x.Status(); !s.Inside || s.Outside {
		t.Errorf("%+v", s)
	}
	x.visit(netip.MustParseAddr("189.9.9.9"))
	if s := x.Status(); !s.Outside || !s.V4 || s.V6 {
		t.Errorf("%+v", s)
	}
	closed := 0
	x.undo = append(x.undo, func() { closed++ })
	x.Close()
	x.Close()
	if _, err := http.Get(at + "/abc"); err == nil || closed != 1 || !x.Status().Ended {
		t.Error("no cerró bien", err, closed)
	}
}

func TestDoorEndsAlone(t *testing.T) {
	x, at := door(t, 100*time.Millisecond)
	time.Sleep(400 * time.Millisecond)
	if _, err := http.Get(at + "/abc"); err == nil || !x.Status().Ended {
		t.Error("sigue abierta")
	}
}

func TestDoorLimitsVisitors(t *testing.T) {
	_, at := door(t, time.Minute)
	for range maxVisitors {
		c, err := net.Dial("tcp", strings.TrimPrefix(at, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	time.Sleep(100 * time.Millisecond)
	if r, err := http.Get(at + "/abc"); err == nil {
		t.Error("acepta demasiadas", r.Status)
	}
}

type fakeGate struct{ opened, closed uint16 }

func (g *fakeGate) open(_ context.Context, _ netip.Addr, p uint16, _ time.Duration) error {
	g.opened = p
	return nil
}
func (g *fakeGate) close(_ context.Context, p uint16) error { g.closed = p; return nil }

func TestGates(t *testing.T) {
	g := &fakeGate{}
	x := &Test{opts: Options{Life: time.Minute}, token: "abc", report: Report{V4: netip.MustParseAddr("192.168.1.5"), Modem: ModemPublic, wan: netip.MustParseAddr("187.1.2.3"), gate: g}}
	x.gates(context.Background(), 4000)
	if len(x.status.Links) != 1 || x.status.Links[0].URL != "http://187.1.2.3:4000/abc" || g.opened != 4000 {
		t.Errorf("%+v %+v", x.status.Links, g)
	}
	x.cleanup()
	if g.closed != 4000 {
		t.Error("dejó abierto el módem")
	}
	g = &fakeGate{}
	x = &Test{report: Report{Modem: ModemShared, wan: netip.MustParseAddr("100.64.1.1"), gate: g}}
	if x.gates(context.Background(), 4000); len(x.status.Links) != 0 || g.opened != 0 {
		t.Error("con la dirección compartida no hay que abrir nada")
	}
	x.addLink(netip.MustParseAddr("2806::1"), 4000)
	if x.status.Links[0].URL != "http://[2806::1]:4000/" || !x.status.Links[0].V6 {
		t.Error(x.status.Links)
	}
}
