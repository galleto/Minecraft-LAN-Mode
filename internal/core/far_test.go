//go:build !windows

package core

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
)

type fakeEntry struct{ open atomic.Bool }

func (f *fakeEntry) Address() netip.Addr {
	if f.open.Load() {
		return netip.MustParseAddr("2001:db8::5")
	}
	return netip.Addr{}
}
func (f *fakeEntry) Close() { f.open.Store(false) }

func farServer(t *testing.T) *Server {
	a, s := newBedrockServer(t)
	set, _ := s.Settings()
	set.Remote, set.Port = true, a.FreeBedrockPort()
	s, err := a.Create(CreateOptions{Settings: set, Provider: "bedrock", Version: "1.26.71.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFarKeepsList(t *testing.T) {
	s := farServer(t)
	props := func() string { b, _ := os.ReadFile(filepath.Join(s.dir, "server.properties")); return string(b) }
	set, _ := s.Settings()
	if !set.Remote || !set.Whitelist || !strings.Contains(props(), "allow-list=true\n") || !strings.Contains(props(), "online-mode=true\n") {
		t.Fatalf("%+v\n%s", set, props())
	}
	if s.SetWhitelist(false) == nil || s.Command("allowlist off") == nil || s.Command("/AllowList  OFF") == nil {
		t.Error("dejó apagar la lista")
	}
	set.Whitelist = false
	if _, err := s.UpdateSettings(set); err != nil || !strings.Contains(props(), "allow-list=true\n") {
		t.Error("los ajustes apagaron la lista", err)
	}
	java := DefaultSettings()
	java.Remote, java.Bedrock, java.Whitelist = true, true, false
	j, err := s.app.Create(CreateOptions{Settings: java, Provider: "paper", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	if set, _ := j.Settings(); !set.Whitelist || !strings.Contains(get(j.dir, "server.properties"), "white-list=true") {
		t.Error("Java a distancia sin lista")
	}
	if j.Command("minecraft:whitelist off") == nil || j.SetWhitelist(false) == nil {
		t.Error("dejó apagar la lista de Java")
	}
}

func TestFarOpensAndCloses(t *testing.T) {
	old := openEntry
	t.Cleanup(func() { openEntry = old })
	s := farServer(t)
	if s.OpenFar(nil) == nil {
		t.Error("abrió con el servidor apagado")
	}
	run := func() { s.mu.Lock(); s.state, s.port = Running, 24565; s.mu.Unlock() }
	stop := func() { s.mu.Lock(); s.hush(); s.state = Stopped; s.mu.Unlock() }
	e := &fakeEntry{}
	openEntry = func(_ context.Context, o cookieremote.EntryOptions) (farEntry, error) {
		if o.Port != s.Snapshot().FarPort || o.Port == 24565 || o.Life != farMost {
			t.Errorf("%+v", o)
		}
		e.open.Store(true)
		return e, nil
	}
	closed := func() bool {
		for range 100 {
			if !e.open.Load() {
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}
	run()
	if err := s.OpenFar(nil); err != nil || s.Snapshot().FarAddress != "2001-db8--5.sslip.io" {
		t.Fatal(err, s.Snapshot().FarAddress)
	}
	s.CloseFar()
	if e.open.Load() || s.Snapshot().FarAddress != "" || s.Snapshot().State != Running {
		t.Error("cerrar la entrada")
	}
	s.OpenFar(nil)
	stop()
	if !closed() || s.Snapshot().FarAddress != "" {
		t.Error("al apagar el servidor debe cerrarse")
	}
	run()
	s.OpenFar(nil)
	e.open.Store(false) // se cerro sola por tiempo
	if v := s.Snapshot(); v.FarAddress != "" || s.OpenFar(nil) != nil || s.Snapshot().FarAddress == "" {
		t.Error("no se puede volver a abrir")
	}
	s.CloseFar()

	started := make(chan bool) // se apaga mientras el sistema pide permiso
	openEntry = func(ctx context.Context, _ cookieremote.EntryOptions) (farEntry, error) {
		close(started)
		<-ctx.Done()
		e.open.Store(true)
		return e, nil
	}
	result := make(chan error, 1)
	go func() { result <- s.OpenFar(nil) }()
	<-started
	if !s.Snapshot().FarBusy {
		t.Error("no avisa que está abriendo")
	}
	stop()
	if err := <-result; err == nil || !closed() || s.Snapshot().FarBusy || s.Snapshot().FarAddress != "" {
		t.Error("quedó abierta tras apagar", err)
	}
}

func TestFarName(t *testing.T) {
	for in, want := range map[string]string{"2001:db8::5": "2001-db8--5.sslip.io", "2001:db8:1:2::": "2001-0db8-0001-0002-0000-0000-0000-0000.sslip.io"} {
		if got := farName(netip.MustParseAddr(in)); got != want {
			t.Error(got)
		}
	}
}

func TestFarTime(t *testing.T) {
	oldEntry, oldLife, oldWarn, oldAgain, oldAwake := openEntry, farLife, farWarn, farAgain, keepAwake
	t.Cleanup(func() {
		openEntry, farLife, farWarn, farAgain, keepAwake = oldEntry, oldLife, oldWarn, oldAgain, oldAwake
	})
	farLife, farWarn, farAgain = 400*time.Millisecond, 200*time.Millisecond, 50*time.Millisecond
	var awake atomic.Int32
	keepAwake = func() func() { awake.Add(1); return func() { awake.Add(-1) } }
	openEntry = func(context.Context, cookieremote.EntryOptions) (farEntry, error) {
		e := &fakeEntry{}
		e.open.Store(true)
		return e, nil
	}
	s := farServer(t)
	people := func(p ...string) { s.mu.Lock(); s.players = p; s.mu.Unlock() }
	wait := func(why string, ok func(Snapshot) bool) {
		t.Helper()
		for range 200 {
			if ok(s.Snapshot()) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(why)
	}
	open := func(v Snapshot) bool { return v.FarAddress != "" }
	shut := func(v Snapshot) bool { return v.FarAddress == "" }
	s.mu.Lock()
	s.state, s.port = Running, 24565
	s.mu.Unlock()
	if err := s.OpenFar(nil); err != nil {
		t.Fatal(err)
	}
	if v := s.Snapshot(); v.FarSoon || v.FarUntil.IsZero() || awake.Load() != 1 {
		t.Error("recién abierta", v.FarSoon, v.FarUntil, awake.Load())
	}
	people("Ana")
	wait("no avisó", func(v Snapshot) bool { return v.FarSoon })
	time.Sleep(400 * time.Millisecond)
	if !open(s.Snapshot()) {
		t.Fatal("se cerró con alguien jugando")
	}
	people()
	wait("no se cerró sin nadie", shut)
	wait("la PC no quedó libre", func(Snapshot) bool { return awake.Load() == 0 })

	s.OpenFar(nil)
	if err := s.SetFarStay(true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(600 * time.Millisecond)
	if v := s.Snapshot(); !open(v) || !v.FarStay || v.FarSoon {
		t.Error("debía quedarse abierta")
	}
	s.SetFarStay(false)
	wait("no volvió al límite", shut)

	s.OpenFar(nil)
	time.Sleep(300 * time.Millisecond)
	s.FarExtend()
	time.Sleep(250 * time.Millisecond)
	if !open(s.Snapshot()) {
		t.Error("no dio más tiempo")
	}
	s.CloseFar()
}
