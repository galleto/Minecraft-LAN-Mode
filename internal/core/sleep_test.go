//go:build !windows

package core

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/doorman"
)

func init() {
	if port := os.Getenv("LANMODE_FAKE_GAME"); port != "" {
		fakeGame(port)
	}
}

// fakeGame convierte este mismo programa en un servidor de mentira.
func fakeGame(port string) {
	l, err := net.Listen("tcp4", ":"+port)
	if err != nil {
		fmt.Println("[1:1:1 INFO]: **** FAILED TO BIND TO PORT!")
		os.Exit(1)
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				c.Read(make([]byte, 100))
				io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 4\r\n\r\njugo")
				c.Close()
			}()
		}
	}()
	fmt.Println("[1:1:1 INFO]: Done (1s)!")
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		switch t := in.Text(); {
		case t == "stop":
			os.Exit(0)
		case t == "crash":
			os.Exit(1)
		case strings.HasPrefix(t, "say "):
			fmt.Println("[1:1:1 INFO]: " + t[4:])
		}
	}
	os.Exit(0)
}

// sleeper es un servidor de Java con un programa de mentira, ya encendido.
func sleeper(t *testing.T, change func(*Settings)) *Server {
	oldUnit, oldAwake := napUnit, keepAwake
	napUnit, keepAwake = 150*time.Millisecond, func() func() { return func() {} }
	a, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	set := DefaultSettings()
	set.Port, set.Sleep = a.FreePort(), 2
	if change != nil {
		change(&set)
	}
	s, err := a.Create(CreateOptions{Settings: set, Provider: "vanilla", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	me, _ := os.Executable()
	put(t, s.dir, "server.jar", "x")
	s.profile.JavaMajor = 25
	t.Setenv("LANMODE_FAKE_GAME", strconv.Itoa(set.Port))
	home := filepath.Join(a.javaDir(), "25", "bin")
	os.MkdirAll(home, 0o755)
	if err := os.WriteFile(filepath.Join(home, "java"), []byte("#!/bin/sh\nexec '"+me+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Shutdown(5 * time.Second)
		napUnit, keepAwake = oldUnit, oldAwake
	})
	s.profile.Sleep = set.Sleep
	boot(t, s)
	return s
}

// boot enciende sin pasar por las descargas.
func boot(t *testing.T, s *Server) {
	t.Helper()
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	until(t, s, Running)
}

func until(t *testing.T, s *Server, want State) {
	t.Helper()
	for range 400 {
		if s.Snapshot().State == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	log, _ := s.LogSince(0)
	t.Fatalf("esperaba %s y está %s: %v\n%s", want, s.Snapshot().State, s.Snapshot().Err, strings.Join(log, "\n"))
}

func at(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

func TestSleepAndWake(t *testing.T) {
	s := sleeper(t, nil)
	port := s.Snapshot().Port
	s.Command("say Ana joined the game")
	time.Sleep(6 * napUnit)
	if v := s.Snapshot(); v.State != Running || len(v.Players) != 1 {
		t.Fatal("se durmió con alguien jugando", v.State, v.Players)
	}
	s.Command("say Ana left the game")
	until(t, s, Sleeping)
	if s.cmd != nil || !s.app.Active() {
		t.Error("dormido no debe quedar el programa, pero la app sigue cuidando la entrada")
	}
	if proto := protocol(t, at(port)); proto != 779 {
		t.Error("mirar la lista: ", proto)
	}
	time.Sleep(3 * napUnit)
	if st := s.Snapshot().State; st != Sleeping {
		t.Fatal("mirar la lista no debe despertarlo", st)
	}
	if got := join(t, at(port), "localhost", "Ana", 779); !strings.Contains(got, "Despertaste") {
		t.Error(got)
	}
	until(t, s, Running)
	until(t, s, Sleeping) // y otra vez, sin nadie
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	until(t, s, Running)
	until(t, s, Sleeping)
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	if v := s.Snapshot(); v.State != Stopped || v.Err != nil || v.Message != "" {
		t.Errorf("%+v", v)
	}
	if c, err := net.Dial("tcp", at(port)); err == nil {
		c.Close()
		t.Error("apagado, no debe atender nadie")
	}
	boot(t, s)
}

func TestNeverSleeps(t *testing.T) {
	s := sleeper(t, func(x *Settings) { x.Sleep = 0 })
	time.Sleep(6 * napUnit)
	if st := s.Snapshot().State; st != Running {
		t.Error(st)
	}
}

// Apagarlo mientras se duerme lo apaga del todo.
func TestStopWhileDozing(t *testing.T) {
	s := sleeper(t, func(x *Settings) { x.Sleep = 1000 })
	s.doze()
	s.Stop()
	until(t, s, Stopped)
	time.Sleep(200 * time.Millisecond)
	if v := s.Snapshot(); v.State != Stopped || v.Err != nil {
		t.Error(v.State, v.Err)
	}
}

// Desde internet solo despierta alguien de la lista, y la entrada sigue abierta.
func TestSleepFar(t *testing.T) {
	s := javaServer(t, true, false)
	e := &fakeEntry{}
	e.open.Store(true)
	put(t, s.dir, "whitelist.json", `[{"uuid":"a","name":"Ana"}]`)
	s.mu.Lock()
	s.state, s.far, s.cancel = Sleeping, e, func() {}
	s.mu.Unlock()
	if s.asleep("", true) == "" || s.asleep("Malo", true) == "" || s.Snapshot().State != Sleeping {
		t.Error("un desconocido lo despertó")
	}
	if s.Snapshot().FarAddress == "" {
		t.Error("dormido debe conservar la entrada")
	}
	s.mu.Lock()
	s.state = Running
	s.mu.Unlock()
	if s.asleep("Malo", true) != "" {
		t.Error("despierto decide el servidor")
	}
}

// En Bedrock mirar no lo despierta; entrar si, y se le hace esperar.
func TestRouse(t *testing.T) {
	game, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer game.Close()
	go http.Serve(game, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.Method+" jugo") }))
	to := game.Addr().(*net.TCPAddr).Port
	look := lookOf(to)
	if !strings.Contains(string(look), "GET jugo") {
		t.Fatalf("%q", look)
	}
	var awake atomic.Bool
	l, _ := net.Listen("tcp4", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	d, err := doorman.Open(doorman.Options{Home: true, V4: true, Port: port, Knock: func(string, string) {},
		Glance: func() ([]byte, bool) { return look, !awake.Load() },
		Rouse:  func() bool { time.Sleep(100 * time.Millisecond); awake.Store(true); return true }})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	d.SetTo(to)
	ask := func(method string) string {
		q, _ := http.NewRequest(method, "http://"+at(port)+"/v1/join/5", strings.NewReader("v=0"))
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			return err.Error()
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if got := ask("GET"); got != "GET jugo" || awake.Load() {
		t.Error("mirar: ", got)
	}
	if got := ask("POST"); got != "POST jugo" || !awake.Load() {
		t.Error("entrar: ", got)
	}
}

// Un servidor de verdad: LANMODE_REAL_SLEEP es la carpeta de datos, como en TestRealFar.
func TestRealSleep(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_SLEEP")
	if data == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_SLEEP=carpeta")
	}
	old := napUnit
	napUnit = 12 * time.Second
	defer func() { napUnit = old }()
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	set := DefaultSettings()
	set.RAMMB, set.Port, set.WorldType, set.Sleep, set.View, set.Whitelist = 1280, a.FreePort(), "flat", 1, 4, false
	kind, version := os.Getenv("LANMODE_TYPE"), os.Getenv("LANMODE_VERSION")
	if p, err := strconv.Atoi(os.Getenv("LANMODE_PORT")); err == nil {
		set.Port = p
	}
	s, err := a.Create(CreateOptions{Settings: set, Provider: kind, Version: version, AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	up := func(want State) time.Duration {
		began := time.Now()
		for s.Snapshot().State != want {
			if s.Snapshot().State == Stopped || time.Since(began) > 90*time.Second {
				log, _ := s.LogSince(0)
				t.Fatal(want, s.Snapshot().State, s.Snapshot().Err, strings.Join(log[max(0, len(log)-15):], "\n"))
			}
			time.Sleep(50 * time.Millisecond)
		}
		return time.Since(began).Round(100 * time.Millisecond)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Log("primer encendido:", up(Running))
	pid := strconv.Itoa(s.cmd.Process.Pid)
	time.Sleep(5 * time.Second)
	cpu := func() (n int) {
		f := strings.Fields(get("/proc/"+pid, "stat"))
		u, _ := strconv.Atoi(f[13])
		k, _ := strconv.Atoi(f[14])
		return u + k
	}
	c := cpu()
	time.Sleep(5 * time.Second)
	rss, _ := exec.Command("ps", "-o", "rss=", "-p", pid).Output()
	kb, _ := strconv.Atoi(strings.TrimSpace(string(rss)))
	t.Logf("sin nadie: %d MB y %.1f %% de un núcleo", kb/1024, float64(cpu()-c)/5)
	t.Log("dormido en:", up(Sleeping))
	if _, err := os.Stat("/proc/" + pid); err == nil {
		t.Error("el programa sigue ahí")
	}
	if kind == "bedrock" {
		get := func(method string) string {
			q, _ := http.NewRequest(method, "http://"+at(set.Port)+"/v1/join/5", strings.NewReader("v=0"))
			r, err := http.DefaultClient.Do(q)
			if err != nil {
				return err.Error()
			}
			defer r.Body.Close()
			b, _ := io.ReadAll(r.Body)
			return fmt.Sprintf("%s %.90q", r.Status, b)
		}
		t.Log("mirar dormido:", get("GET"))
		if s.Snapshot().State != Sleeping {
			t.Error("mirar lo despertó")
		}
		began := time.Now()
		t.Log("entrar dormido:", get("POST"), "esperando", time.Since(began).Round(100*time.Millisecond))
		if s.Snapshot().State != Running {
			t.Error("no despertó")
		}
		return
	}
	if got := protocol(t, at(set.Port)); got != 779 {
		t.Error("mirar dormido: ", got)
	}
	t.Log("entrar dormido:", join(t, at(set.Port), "localhost", "Ana", 779))
	t.Log("despertó en:", up(Running))
	proto := 0
	for i := 0; proto == 0 && i < 20; i++ {
		time.Sleep(300 * time.Millisecond)
		proto = protocol(t, at(set.Port))
	}
	if got := join(t, at(set.Port), "localhost", "Ana", proto); got != "entra" {
		t.Error("ya despierto: ", got)
	}
}

// Si se cae en marcha, vuelve solo; si no para de caerse, se queda apagado con su error.
func TestRevive(t *testing.T) {
	old := announce
	t.Cleanup(func() { announce = old })
	var live atomic.Int32 // anuncios en la red a la vez
	announce = func(ctx context.Context, _ string, _ int) { live.Add(1); <-ctx.Done(); live.Add(-1) }
	s := sleeper(t, func(x *Settings) { x.Sleep = 0 })
	for i := range reviveMost {
		s.Command("crash")
		for range 500 {
			s.mu.Lock()
			back := s.state == Running && len(s.falls) == i+1
			s.mu.Unlock()
			if back {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if v := s.Snapshot(); v.State != Running || FellText(v) == "" {
			t.Fatal("no volvió", i, v.State, v.Err)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if n := live.Load(); n != 1 {
		t.Error("anuncios a la vez:", n)
	}
	s.Command("crash")
	until(t, s, Stopped)
	if s.Snapshot().Err == nil {
		t.Error("debía quedarse apagado y decir por qué")
	}
	time.Sleep(50 * time.Millisecond)
	if n := live.Load(); n != 0 {
		t.Error("apagado y se sigue anunciando:", n)
	}
}

func TestMemoryArgs(t *testing.T) {
	for _, c := range []struct {
		kind  string
		major int
		want  int
	}{{"vanilla", 25, 2}, {"fabric", 25, 1}, {"paper", 21, 1}, {"vanilla", 8, 0}} {
		if got := memoryArgs(c.kind, c.major); len(got) != c.want {
			t.Error(c, got)
		}
	}
}

// Como TestRealSleep, pero matando al servidor en marcha: debe volver solo.
func TestRealRevive(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_REVIVE")
	if data == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_REVIVE=carpeta")
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	set := DefaultSettings()
	set.RAMMB, set.Port, set.WorldType, set.View, set.Whitelist = 1280, a.FreePort(), "flat", 4, false
	s, err := a.Create(CreateOptions{Settings: set, Provider: os.Getenv("LANMODE_TYPE"), Version: os.Getenv("LANMODE_VERSION"), AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	up := func(fell bool) {
		t.Helper()
		began := time.Now()
		for v := s.Snapshot(); v.State != Running || v.Fell.IsZero() == fell; v = s.Snapshot() {
			if v.State == Stopped && time.Since(began) > time.Second || time.Since(began) > 90*time.Second {
				log, _ := s.LogSince(0)
				t.Fatal(v.State, v.Err, strings.Join(log[max(0, len(log)-15):], "\n"))
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Log("listo en", time.Since(began).Round(100*time.Millisecond))
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	up(false)
	args, _ := os.ReadFile("/proc/" + strconv.Itoa(s.cmd.Process.Pid) + "/cmdline")
	t.Log(strings.ReplaceAll(string(args), "\x00", " "))
	time.Sleep(4 * time.Second)
	s.cmd.Process.Kill()
	up(true)
	t.Log(FellText(s.Snapshot()), "versión en la red:", protocol(t, at(set.Port)))
}
