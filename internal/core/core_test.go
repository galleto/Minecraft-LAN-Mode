package core

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/galleto/Minecraft-LAN-Mode/internal/config"
)

type nopCloser struct{ *strings.Builder }

func (nopCloser) Close() error { return nil }

func newTestServer(t *testing.T, version string) (*App, *Server) {
	t.Helper()
	a, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.Create(CreateOptions{Settings: DefaultSettings(), Provider: "vanilla", Version: version, AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	return a, s
}

func TestCreateNeedsEULA(t *testing.T) {
	a, _, _ := Open(t.TempDir())
	if _, err := a.Create(CreateOptions{Settings: DefaultSettings(), Provider: "vanilla", Version: "26.4.1"}); err == nil {
		t.Error("no debe crear sin EULA")
	}
	if left, _ := os.ReadDir(a.serversDir()); len(left) != 0 {
		t.Error("dejó una carpeta")
	}
}

func TestDefaultsAndReload(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	p, _ := config.ReadProperties(filepath.Join(s.dir, "server.properties"))
	if p["online-mode"] != "false" || p["white-list"] != "false" {
		t.Errorf("valores por defecto: %v", p)
	}
	other, _ := a.Create(CreateOptions{Settings: DefaultSettings(), Provider: "vanilla", Version: "1.21", AcceptEULA: true})
	if other.dir == s.dir {
		t.Fatal("dos servidores comparten carpeta")
	}
	os.WriteFile(filepath.Join(other.dir, profileFile), []byte("{roto"), 0o644)
	b, warnings, err := Open(a.dataDir)
	if err != nil || len(warnings) != 1 || len(b.Servers()) != 1 {
		t.Fatalf("%v %v %d", err, warnings, len(b.Servers()))
	}
	before, _ := s.Settings()
	after, _ := b.Servers()[0].Settings()
	if before != after || after != DefaultSettings() {
		t.Errorf("%+v\n%+v", before, after)
	}
}

func TestLogFormats(t *testing.T) {
	var in strings.Builder
	a, _, _ := Open(t.TempDir())
	s := newServer(a, "x", "", profile{Version: "26.4.1"})
	s.state, s.stdin = Starting, nopCloser{&in}
	for _, l := range []string{
		`[10:00:00] [Server thread/INFO]: Done (3.2s)! For help, type "help"`,
		`[10:00:01] [Server thread/INFO]: System chat: Alex joined the game`,
		`[10:00:02] [Server thread/INFO]: Steve joined the game`,
		`[10:00:03 INFO]: Paper joined the game`,
		`[10:00:04] [Server thread/INFO]: <Alex> Falso joined the game`,
		"[10:00:04 INFO]: System chat: \x1b[38;2;255;255;85mColor joined the game\x1b[0m",
		`[10:00:05] [Server thread/INFO]: System chat: Alex left the game`,
	} {
		s.addLine(l, Settings{PvP: false})
	}
	v := s.Snapshot()
	if v.State != Running || !slices.Equal(v.Players, []string{"Steve", "Paper", "Color"}) {
		t.Errorf("%v %v", v.State, v.Players)
	}
	if in.String() != "gamerule pvp false\n" {
		t.Errorf("comandos: %q", in.String())
	}
}

func TestPvPRule(t *testing.T) {
	for v, want := range map[string]bool{"1.18.1": false, "1.21.8": false, "1.21.9": true, "1.21.11": true, "26.4.1": true,
		"1.21.9-pre1": true, "25w34a": false, "25w35a": true, "26.4-snapshot-2": true} {
		if pvpIsGamerule(v) != want {
			t.Errorf("%s: esperaba %v", v, want)
		}
	}
}

func TestPlayerNamesCannotInject(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	for _, n := range []string{"", "a b", "a\nop b", "@a", "nombre_demasiado_largo"} {
		if CheckPlayerName(n) == nil {
			t.Errorf("aceptó %q", n)
		}
	}
	if s.Command("say a\nop b") == nil {
		t.Error("aceptó un salto de línea")
	}
}

func TestPremiumSwitchBacksUpWorld(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	w := filepath.Join(s.dir, "world")
	os.MkdirAll(filepath.Join(w, "region"), 0o755)
	os.WriteFile(filepath.Join(w, "level.dat"), []byte("mundo"), 0o644)
	os.WriteFile(filepath.Join(w, "session.lock"), []byte("x"), 0o644)

	set, _ := s.Settings()
	set.Difficulty = "hard"
	if path, err := s.UpdateSettings(set); err != nil || path != "" {
		t.Fatalf("un ajuste normal no necesita copia: %q %v", path, err)
	}
	set.NonPremium = false
	path, err := s.UpdateSettings(set)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "world/level.dat" {
		t.Errorf("contenido de la copia: %v", z.File)
	}
	r, _ := z.File[0].Open()
	if b, _ := io.ReadAll(r); string(b) != "mundo" {
		t.Errorf("%q", b)
	}
	set.Seed = "otra"
	if _, err := s.UpdateSettings(set); err == nil {
		t.Error("no debe cambiar la semilla de un mundo creado")
	}
}

func TestOnlyOneTaskAtATime(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	if _, err := s.begin("x"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.begin("y"); err == nil {
		t.Error("permitió dos tareas")
	}
	s.finish("", context.Canceled)
	if v := s.Snapshot(); v.State != Stopped || v.Err != nil {
		t.Errorf("%+v", v)
	}
}

func TestPaperPvPInEveryDimension(t *testing.T) {
	var in strings.Builder
	a, _, _ := Open(t.TempDir())
	s := newServer(a, "x", "", profile{Provider: "paper", Version: "1.21.11"})
	s.state, s.stdin = Starting, nopCloser{&in}
	s.addLine("[10:00:00 INFO]: Done (3.2s)!", Settings{PvP: false})
	if strings.Count(in.String(), "run gamerule pvp false\n") != 3 {
		t.Errorf("%q", in.String())
	}
}
