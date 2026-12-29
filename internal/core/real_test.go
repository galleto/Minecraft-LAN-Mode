package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
	"github.com/galleto/Minecraft-LAN-Mode/internal/world"
)

// Usa servidores de verdad: LANMODE_REAL es la carpeta de datos (puede traer ya java/)
// y LANMODE_WORLD un mundo de prueba de la 1.21.9. Baja cientos de MB.
func TestRealServers(t *testing.T) {
	data := os.Getenv("LANMODE_REAL")
	if data == "" {
		t.Skip("servidores de verdad: LANMODE_REAL=carpeta")
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	set := DefaultSettings()
	set.RAMMB, set.Port, set.PvP = 1024, a.FreePort(), false
	if os.Getenv("LANMODE_WORLD") != "" {
		set.Port++ // las dos variantes se pueden ejecutar a la vez
	}
	step := func(s *Server, name string, start func() error) {
		t.Helper()
		began := time.Now()
		if err := start(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for time.Since(began) < 4*time.Minute {
			v := s.Snapshot()
			if v.State == Running || v.State == Stopped {
				if v.Err != nil {
					log, _ := s.LogSince(0)
					t.Fatalf("%s: %v\n%s", name, v.Err, log[max(0, len(log)-15):])
				}
				t.Logf("%s: %s en %s. %s", name, v.State, time.Since(began).Round(time.Second), v.Message)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("%s: no terminó", name)
	}
	change := func(s *Server, typ, version string) {
		t.Helper()
		p, _ := provider.Get(typ)
		step(s, "cambiar a "+typ+" "+version, func() error { return s.Change(p, version) })
	}
	cycle := func(s *Server) {
		t.Helper()
		step(s, "iniciar "+s.Snapshot().Provider+" "+s.Snapshot().Version, s.Start)
		if reply, err := s.Ask(func() error { return s.Command("gamerule pvp") }); err == nil {
			t.Log("   ", reply)
		}
		if path, err := s.Backup(); err != nil {
			t.Fatal("copia en línea: ", err)
		} else if list, _ := s.Backups(); list[0].Path != path {
			t.Fatal("la copia no sale en la lista")
		}
		s.Stop()
		<-s.idle()
		if v := s.Snapshot(); v.Err != nil {
			t.Fatal(v.Err)
		}
	}
	nether := func(s *Server, dir string) {
		t.Helper()
		if b := get(s.dir, dir+"/marca.txt"); b != "nether" {
			t.Errorf("el Nether no está en %s: %s", dir, b)
		}
	}

	if src := os.Getenv("LANMODE_WORLD"); src != "" {
		w, err := world.Open(src)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		s, err := a.CreateFromWorld(context.Background(), CreateOptions{Settings: set, Provider: "paper", Version: "1.21.11", AcceptEULA: true}, w, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		put(t, s.dir, "world/DIM-1/marca.txt", "nether")
		cycle(s)
		nether(s, "world_nether/DIM-1")
		paper, _ := s.Backups()
		change(s, "vanilla", "1.21.11")
		nether(s, "world/DIM-1")
		cycle(s)
		change(s, "paper", "1.21.11")
		cycle(s)
		nether(s, "world_nether/DIM-1")
		change(s, "paper", "26.4.1") // Paper pasa el mundo a la forma nueva
		cycle(s)
		if _, err := os.Stat(filepath.Join(s.dir, "world/dimensions/minecraft/the_nether")); err != nil {
			t.Error(err)
		}
		step(s, "restaurar la primera copia", func() error { return s.Restore(paper[0]) })
		nether(s, "world_nether/DIM-1")
		cycle(s)
		return
	}
	set.WorldType = "minecraft:flat"
	for _, x := range WorldTypes {
		if x.Label == "Plano" {
			set.WorldType = x.Value
		}
	}
	if old := a.Servers(); len(old) > 0 { // seguir con un servidor de Paper que ya exista
		change(old[0], "vanilla", "26.4.1")
		cycle(old[0])
		change(old[0], "paper", "26.4.1")
		cycle(old[0])
		return
	}
	s, err := a.Create(CreateOptions{Settings: set, Provider: "fabric", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	cycle(s)
	change(s, "fabric", "26.4.1")
	cycle(s)
	change(s, "paper", "26.4.1")
	cycle(s)
	change(s, "vanilla", "26.4.1")
	cycle(s)
	change(s, "paper", "26.4.1")
	cycle(s)
}
