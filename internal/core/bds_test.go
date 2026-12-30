//go:build !windows

package core

import (
	"archive/zip"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/backup"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

func newBedrockServer(t *testing.T) (*App, *Server) {
	t.Helper()
	if why := provider.BedrockSystem(); why != "" {
		t.Skip(why)
	}
	a, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	set := DefaultSettings()
	set.Name, set.Port = "Casa Peña; 2", a.FreeBedrockPort()
	s, err := a.Create(CreateOptions{Settings: set, Provider: "bedrock", Version: "1.26.71.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	return a, s
}

func TestBedrockSettings(t *testing.T) {
	a, s := newBedrockServer(t)
	b, _ := os.ReadFile(filepath.Join(s.dir, "server.properties"))
	for _, want := range []string{"server-name=Casa Peña, 2\n", "online-mode=true\n", "allow-list=false\n", "level-name=world\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("falta %q en:\n%s", want, b)
		}
	}
	set, err := s.Settings()
	if err != nil || set.NonPremium || set.Bedrock || set.Name != "Casa Peña; 2" {
		t.Errorf("%+v %v", set, err)
	}
	if s.CanOfferBedrock() || !s.Snapshot().Pure() {
		t.Error("ya es de Bedrock")
	}
	if err := s.SetWhitelist(true); err != nil {
		t.Fatal(err)
	}
	if set, _ = s.Settings(); !set.Whitelist {
		t.Error("la whitelist no se guardó")
	}
	if p := a.FreeBedrockPort(); p == set.Port {
		t.Error("repite el puerto")
	}
	paper, _ := provider.Get("paper")
	if _, err := s.change(context.Background(), paper, "26.3"); err == nil {
		t.Error("dejó pasar un mundo de Bedrock a Paper")
	}
	java := Backup{Path: filepath.Join(s.backupsDir(), "x.zip"), Meta: backup.Meta{Provider: "paper"}}
	if err := s.Restore(java); err == nil {
		t.Error("dejó restaurar un mundo de Java")
	}
}

func TestGamertags(t *testing.T) {
	_, s := newBedrockServer(t)
	for name, ok := range map[string]bool{"Mi Hermana 2": true, "Peña#1234": true, "": false, " x": false, `a" b`: false, "@a": false, "a\nb": false, strings.Repeat("x", 21): false} {
		if (s.CheckPlayer(name) == nil) != ok {
			t.Errorf("%q", name)
		}
	}
	if s.Player(Ban, "Ana") == nil || s.Player(Op, "Ana") == nil {
		t.Error("ni se bloquea ni se da admin a quien no está")
	}
}

func TestInstallKeepsUserFiles(t *testing.T) {
	_, s := newBedrockServer(t)
	path := filepath.Join(t.TempDir(), "b.zip")
	pack := func(files map[string]string) {
		f, _ := os.Create(path)
		z := zip.NewWriter(f)
		for n, text := range files {
			w, _ := z.Create(n)
			w.Write([]byte(text))
		}
		z.Close()
		f.Close()
	}
	put(t, s.dir, "allowlist.json", "[1]")
	put(t, s.dir, "worlds/world/level.dat", "mundo")
	pack(map[string]string{bedrockProgram(): "x", "allowlist.json": "[]", "permissions.json": "[]", "server.properties": "# ayuda\nserver-name=Dedicated Server\nview-distance=32\n", "data/a": "1"})
	if err := s.installBDS(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(s.dir, n)); return string(b) }
	if read("allowlist.json") != "[1]" || read("permissions.json") != "[]" || read("worlds/world/level.dat") != "mundo" {
		t.Error("tocó archivos del usuario")
	}
	if p := read("server.properties"); !strings.Contains(p, "# ayuda\nserver-name=Casa Peña, 2\nview-distance=32\n") {
		t.Errorf("ajustes:\n%s", p)
	}
	if st, err := os.Stat(filepath.Join(s.dir, bedrockProgram())); err != nil || st.Mode()&0o100 == 0 {
		t.Error("el programa no se puede ejecutar")
	}
	for _, bad := range []string{"../fuera", "worlds/world/level.dat"} {
		pack(map[string]string{bad: "x"})
		if s.installBDS(context.Background(), path) == nil {
			t.Errorf("aceptó %q", bad)
		}
	}
	if err := s.identity(); err != nil {
		t.Fatal(err)
	}
	key := read("keys/server_identity_key.pem")
	if s.identity(); key == "" || read("keys/server_identity_key.pem") != key {
		t.Error("la clave tiene que ser siempre la misma")
	}
}

// Un script hace de servidor de Bedrock.
func TestBedrockLines(t *testing.T) {
	const at = "echo '[2026-12-30 14:15:04:708 INFO] "
	const loop = "while read l; do echo \"$l\" >> ordenes; case \"$l\" in " +
		"'save query') " + at + "Data saved. Files are now ready to be copied.'; echo 'world/level.dat:5, world/db/CURRENT:2';; " +
		"stop) exit 0;; esac; done\n"
	run := func(script string) *Server {
		_, s := newBedrockServer(t)
		program := filepath.Join(t.TempDir(), "bds")
		os.WriteFile(program, []byte("#!/bin/sh\n"+script), 0o755)
		put(t, s.dir, "worlds/world/level.dat", "12345 y lo que escribe después")
		put(t, s.dir, "worlds/world/db/CURRENT", "ab")
		if _, err := s.begin("x"); err != nil {
			t.Fatal(err)
		}
		set, _ := s.Settings()
		if err := s.launch(program, set); err != nil {
			t.Fatal(err)
		}
		return s
	}
	until := func(s *Server, ok func(Snapshot) bool) {
		t.Helper()
		for range 100 {
			if ok(s.Snapshot()) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("no llegó: %+v", s.Snapshot())
	}

	s := run(at + "Accepting clients on [::]:19132'\n" + at + "Server started.'\n" +
		at + "Player connected: Mi Hermana 2, xuid: 253, pfid: 1'\n" + at + "Player connected: Ana, xuid: 1'\n" +
		at + "Player disconnected: Ana, xuid: 1, pfid: 2'\n" + loop)
	until(s, func(v Snapshot) bool {
		return v.State == Running && len(v.Players) == 1 && v.Players[0] == "Mi Hermana 2"
	})
	if v := s.Snapshot(); v.Bedrock != v.Port || v.Port == 0 {
		t.Errorf("puertos %+v", v)
	}
	if err := s.Player(Op, "Mi Hermana 2"); err != nil {
		t.Fatal(err)
	}
	path, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2 || z.File[0].Name != "world/level.dat" || z.File[0].UncompressedSize64 != 5 {
		t.Errorf("copia %+v", z.File)
	}
	s.Stop()
	<-s.idle()
	if v := s.Snapshot(); v.Err != nil {
		t.Error(v.Err)
	}
	orders, _ := os.ReadFile(filepath.Join(s.dir, "ordenes"))
	if o := string(orders); !strings.HasPrefix(o, "gamerule pvp true\nop \"Mi Hermana 2\"\nsave hold\nsave query\n") || !strings.HasSuffix(o, "save resume\nstop\n") {
		t.Errorf("órdenes:\n%s", o)
	}
	b, _ := s.Backups()
	if err := s.Restore(b[0]); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	if x, _ := os.ReadFile(filepath.Join(s.dir, "worlds", "world", "level.dat")); string(x) != "12345" || s.Snapshot().Err != nil {
		t.Errorf("restaurar: %q %v", x, s.Snapshot().Err)
	}

	s = run(at + "Server started.'\n" + loop) // sin "Accepting clients": puerto ocupado
	<-s.idle()
	if _, ok := s.Snapshot().Err.(*PortBusyError); !ok {
		t.Errorf("no avisa del puerto: %v", s.Snapshot().Err)
	}
}

func TestBedrockFileList(t *testing.T) {
	for _, bad := range []string{"", "world/a", "world/a:x", "../b:1", "otro/a:1", "world/../../a:1"} {
		if _, err := parseBedrockFiles("/x", "world", bad); err == nil {
			t.Errorf("aceptó %q", bad)
		}
	}
}

// El servidor de Mojang de verdad: LANMODE_REAL_BDS=carpeta
func TestRealBedrockServer(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_BDS")
	if data == "" {
		t.Skip("solo a mano")
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(20 * time.Second)
	set := DefaultSettings()
	set.Name, set.Port, set.PvP, set.Difficulty = "Casa Peña", 19150, false, "hard"
	s, err := a.Create(CreateOptions{Settings: set, Provider: "bedrock", Version: "0", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	start := func() {
		t.Helper()
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		for range 600 {
			if v := s.Snapshot(); v.State == Running {
				return
			} else if v.State == Stopped {
				lines, _ := s.LogSince(0)
				t.Fatalf("%v\n%s", v.Err, strings.Join(lines, "\n"))
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("no inició")
	}
	began := time.Now()
	start()
	t.Log("listo en", time.Since(began).Round(time.Second), "versión", s.Snapshot().Version)
	for _, send := range []func() error{
		func() error { return s.Player(WhitelistAdd, "Mi Hermana 2") },
		func() error { return s.SetWhitelist(true) },
		func() error { return s.Command("gamerule pvp") },
	} {
		reply, err := s.Ask(send)
		t.Log(reply, err)
	}
	if _, err := s.Backup(); err != nil {
		t.Fatal(err)
	}
	s.Stop()
	<-s.idle()
	b, err := s.Backups()
	if err != nil || len(b) != 1 || b[0].Bad {
		t.Fatal(b, err)
	}
	if err := s.Restore(b[0]); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	if v := s.Snapshot(); v.Err != nil {
		t.Fatal(v.Err)
	}
	start()
	if set, _ := s.Settings(); !set.Whitelist || set.Name != "Casa Peña" {
		t.Errorf("%+v", set)
	}
	if r := s.CheckFirewall(); true {
		t.Log("firewall", r)
	}
	s.Stop()
	<-s.idle()
	lines, _ := s.LogSince(0)
	for _, l := range lines {
		if strings.Contains(l, "Creating") || strings.Contains(l, "CREATING") || strings.Contains(l, "ERROR") {
			t.Error("no abrió el mundo restaurado:", l)
		}
	}
	l, err := net.Listen("tcp", ":19150")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	if _, ok := s.Start().(*PortBusyError); !ok {
		t.Error("no avisa del puerto ocupado")
	}
}
