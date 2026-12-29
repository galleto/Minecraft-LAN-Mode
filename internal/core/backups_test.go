package core

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
)

func put(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		return "(no está)"
	}
	return string(b)
}

func paperWorld(t *testing.T, s *Server, mark string) {
	put(t, s.dir, "world/level.dat", mark)
	put(t, s.dir, "world_nether/level.dat", mark)
	put(t, s.dir, "world_nether/DIM-1/region/r.0.0.mca", "nether "+mark)
	put(t, s.dir, "world_the_end/DIM1/region/r.0.0.mca", "end "+mark)
}

func wait(t *testing.T, s *Server) Snapshot {
	t.Helper()
	select {
	case <-s.idle():
	case <-time.After(10 * time.Second):
		t.Fatal("no terminó")
	}
	return s.Snapshot()
}

func TestBackupAndRestorePaperWorld(t *testing.T) {
	_, s := newTestServer(t, "1.21.11")
	s.profile.Provider = "paper"
	if _, err := s.Backup(); err == nil {
		t.Error("copió un servidor sin mundo")
	}
	paperWorld(t, s, "uno")
	put(t, s.dir, "server.jar", "paper")
	path, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}

	// Despues el servidor pasa a otro tipo y version, con otro mundo.
	os.RemoveAll(filepath.Join(s.dir, "world_nether"))
	put(t, s.dir, "world/level.dat", "dos")
	put(t, s.dir, "world/DIM-1/region/r.0.0.mca", "nether dos")
	s.profile.Provider, s.profile.Version = "vanilla", "26.4.1"
	list, err := s.Backups()
	if err != nil || len(list) != 1 || list[0].Path != path || list[0].Provider != "paper" {
		t.Fatalf("%+v %v", list, err)
	}
	if text := s.RestoreText(list[0]); !strings.Contains(text, "Paper 1.21.11") {
		t.Error(text)
	}
	if err := s.Restore(list[0]); err != nil {
		t.Fatal(err)
	}
	v := wait(t, s)
	if v.Err != nil || v.Provider != "paper" || v.Version != "1.21.11" {
		t.Fatalf("%+v", v)
	}
	for name, want := range map[string]string{
		"world/level.dat": "uno", "world_nether/DIM-1/region/r.0.0.mca": "nether uno", "world_the_end/DIM1/region/r.0.0.mca": "end uno",
		"world/DIM-1/region/r.0.0.mca": "(no está)", "server.jar": "(no está)", ".anterior/world/level.dat": "(no está)",
	} {
		if got := get(s.dir, name); got != want {
			t.Errorf("%s: %q, se esperaba %q", name, got, want)
		}
	}
	// El mundo que habia tambien tiene su copia, y se puede volver a el.
	list, _ = s.Backups()
	if len(list) != 2 {
		t.Fatalf("copias: %+v", list)
	}
	other := list[0]
	if other.Path == path {
		other = list[1]
	}
	if err := s.Restore(other); err != nil {
		t.Fatal(err)
	}
	if v := wait(t, s); v.Err != nil || v.Version != "26.4.1" || get(s.dir, "world/DIM-1/region/r.0.0.mca") != "nether dos" || get(s.dir, "world/level.dat") != "dos" {
		t.Errorf("%+v", v)
	}
	if err := s.DeleteBackup(other); err != nil {
		t.Error(err)
	}
	if err := s.DeleteBackup(Backup{Path: filepath.Join(s.dir, "x.zip")}); err == nil {
		t.Error("borró algo que no es una copia")
	}
}

func TestBadBackupChangesNothing(t *testing.T) {
	_, s := newTestServer(t, "1.21.11")
	put(t, s.dir, "world/level.dat", "bueno")
	good, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(good)
	outside := filepath.Join(s.backupsDir(), "2026-01-01_00-00-00.zip")
	f, _ := os.Create(outside)
	z := zip.NewWriter(f)
	for _, n := range []string{"world/level.dat", "../../fuera.txt"} {
		w, _ := z.Create(n)
		w.Write([]byte("malo"))
	}
	z.Close()
	f.Close()
	os.WriteFile(filepath.Join(s.backupsDir(), "2026-01-02_00-00-00.zip"), b[:len(b)/2], 0o644)
	list, _ := s.Backups()
	if len(list) != 3 || !list[1].Bad {
		t.Fatalf("%+v", list)
	}
	for _, x := range list[1:] {
		if err := s.Restore(x); err != nil {
			t.Fatal(err)
		}
		if v := wait(t, s); v.Err == nil {
			t.Errorf("restauró %s", x.Path)
		}
		if get(s.dir, "world/level.dat") != "bueno" || get(s.dir, restoreDir+"/world/level.dat") != "(no está)" {
			t.Errorf("%s tocó el mundo o dejó restos", x.Path)
		}
	}
	if _, err := os.Stat(filepath.Join(s.app.dataDir, "fuera.txt")); err == nil {
		t.Error("escribió fuera")
	}
}

func TestJoinDims(t *testing.T) {
	_, s := newTestServer(t, "1.21.11")
	paperWorld(t, s, "x")
	put(t, s.dir, "world/DIM-1/region/viejo.mca", "de antes de Paper")
	if err := s.joinDims(); err != nil {
		t.Fatal(err)
	}
	if get(s.dir, "world/DIM-1/region/r.0.0.mca") != "nether x" || get(s.dir, "world/DIM1/region/r.0.0.mca") != "end x" {
		t.Error("no juntó las dimensiones")
	}
	if get(s.dir, "world/DIM-1/region/viejo.mca") != "(no está)" || get(s.dir, "world_nether/level.dat") != "(no está)" {
		t.Error("mezcló o dejó restos")
	}
}

func TestDescribeChange(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	put(t, s.dir, "world/level.dat", "x")
	all := []provider.Version{{ID: "26.4.1", Beta: true}, {ID: "26.3"}}
	paper, _ := provider.Get("paper")
	vanilla, _ := provider.Get("vanilla")
	if c := s.DescribeChange(all, paper, "26.4.1"); c.Older || len(c.Risks) != 1 || !strings.Contains(c.Risks[0], "pruebas") || !strings.Contains(c.Text, "copia") {
		t.Errorf("%+v", c)
	}
	if c := s.DescribeChange(all, vanilla, "26.3"); !c.Older || !strings.Contains(c.Text, "Tus amigos") {
		t.Errorf("%+v", c)
	}
	s.profile.Provider = "paper"
	put(t, s.dir, "plugins/x.jar", "")
	if c := s.DescribeChange(all, vanilla, "26.4.1"); !strings.Contains(strings.Join(c.Risks, " "), "plugins") {
		t.Errorf("%+v", c)
	}
	if c := s.DescribeChange(all, paper, "26.4.1"); !strings.HasPrefix(c.Title, "Actualizar") {
		t.Errorf("%+v", c)
	}
}

func TestAnnouncesWhileOnline(t *testing.T) {
	got := make(chan context.Context, 1)
	old := announce
	announce = func(ctx context.Context, name string, port int) { got <- ctx }
	defer func() { announce = old }()
	_, s := newTestServer(t, "1.21")
	s.begin("x")
	s.state, s.stdin = Starting, nopCloser{&strings.Builder{}}
	s.addLine(`[10:00:00] [Server thread/INFO]: Done (3.2s)!`, Settings{Name: "Casa", Port: 25565})
	ctx := <-got
	if ctx.Err() != nil {
		t.Fatal("dejó de anunciar antes de tiempo")
	}
	s.Stop()
	if ctx.Err() == nil {
		t.Error("sigue anunciando un servidor que se apaga")
	}
}

// Paper 26 guarda aparte los datos generales; sin ellos Vanilla no abre el mundo.
func TestLeavePaper26(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	put(t, s.dir, "world/level.dat", "x")
	put(t, s.dir, "world/data/minecraft/world_clocks.dat", "viejo")
	for _, d := range []string{"overworld", "the_nether"} {
		for _, f := range []string{"world_gen_settings", "world_clocks", "raids"} {
			put(t, s.dir, "world/dimensions/minecraft/"+d+"/data/minecraft/"+f+".dat", d)
		}
	}
	for range 2 { // repetirlo no cambia nada
		if err := s.joinDims(); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{
			"world/data/minecraft/world_gen_settings.dat": "overworld", "world/data/minecraft/world_clocks.dat": "overworld",
			"world/dimensions/minecraft/overworld/data/minecraft/raids.dat":               "overworld",
			"world/dimensions/minecraft/the_nether/data/minecraft/raids.dat":              "the_nether",
			"world/dimensions/minecraft/the_nether/data/minecraft/world_gen_settings.dat": "(no está)",
		} {
			if got := get(s.dir, name); got != want {
				t.Errorf("%s: %q, se esperaba %q", name, got, want)
			}
		}
	}
}
