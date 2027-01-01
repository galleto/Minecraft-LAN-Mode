package core

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

func packZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Server Pack.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, s := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

func packServer(t *testing.T, w Wanted) *Server {
	t.Helper()
	a, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.Create(CreateOptions{Settings: DefaultSettings(), Provider: "forge", Version: "1.18.2", AcceptEULA: true, Pack: &w})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestServerPack(t *testing.T) {
	files := map[string]string{
		"Pack/mods/zombis.jar": "mod", "Pack/mods/missingmodschecker-forge-1.jar": "x", "Pack/config/a.toml": "a", "Pack/world/datapacks/d.zip": "d",
		"Pack/start.sh": "x", "Pack/forge-1.18.2-40.2.0-installer.jar": "x", "Pack/libraries/x.jar": "x", "Pack/eula.txt": "eula=false", "Pack/ops.json": "malo", "Pack/user_jvm_args.txt": "-Xmx99G",
		"Pack/server.properties": "level-type=lostcities\\:lostcities\nmax-tick-time=-1\nserver-port=1\nonline-mode=false\nallow-flight=true\nmotd=otro\n",
	}
	path := packZip(t, files)
	s := packServer(t, Wanted{Title: "DeceasedCraft", File: path, Loader: "40.2.0"})
	before, _ := s.Settings()
	if err := s.installPending(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"mods/zombis.jar", "config/a.toml", "world/datapacks/d.zip"} {
		if _, err := os.Stat(filepath.Join(s.dir, f)); err != nil {
			t.Error(err)
		}
	}
	for _, f := range []string{"start.sh", "forge-1.18.2-40.2.0-installer.jar", "libraries", "ops.json", "user_jvm_args.txt", "mods/missingmodschecker-forge-1.jar", "Pack"} {
		if _, err := os.Stat(filepath.Join(s.dir, f)); err == nil {
			t.Error("no debía copiarse", f)
		}
	}
	if !config.EULAAccepted(s.dir) {
		t.Error("el modpack cambió la EULA")
	}
	props, _ := config.ReadProperties(filepath.Join(s.dir, "server.properties"))
	if props["level-type"] != "lostcities:lostcities" || props["max-tick-time"] != "-1" || props["allow-flight"] != "true" {
		t.Error(props)
	}
	after, err := s.Settings()
	if err != nil || after.Port != before.Port || after.NonPremium != before.NonPremium || after.Name != before.Name {
		t.Errorf("%+v %v", after, err)
	}
	// Cambiar otro ajuste no pierde el tipo de mundo del modpack.
	after.MaxPlayers = 5
	if _, err := s.UpdateSettings(after); err != nil {
		t.Fatal(err)
	}
	if props, _ := config.ReadProperties(filepath.Join(s.dir, "server.properties")); props["level-type"] != "lostcities:lostcities" {
		t.Error(props["level-type"])
	}
	if p := s.profile; p.Pack != nil || p.FromPack == nil || p.FromPack.File != "" || p.packLoader("forge", "1.18.2") != "40.2.0" || p.packLoader("forge", "1.20.1") != "" {
		t.Errorf("%+v", p)
	}
	if f, ok := s.FriendMods(); !ok || !strings.Contains(f.Text(), "CurseForge") {
		t.Error(f.Text())
	}
}

func TestServerPackKeepsMyWorld(t *testing.T) {
	path := packZip(t, map[string]string{"mods/a.jar": "x", "world/level.dat": "suyo", "server.properties": "level-type=lostcities\nlevel-seed=9\n"})
	s := packServer(t, Wanted{Title: "P", File: path})
	os.MkdirAll(filepath.Join(s.dir, "world"), 0o755)
	os.WriteFile(filepath.Join(s.dir, "world", "level.dat"), []byte("mio"), 0o644)
	if err := s.installPending(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.dir, "world", "level.dat")); string(b) != "mio" {
		t.Errorf("se pisó el mundo: %s", b)
	}
	if set, _ := s.Settings(); set.WorldType != "normal" || set.Seed != "" {
		t.Errorf("%+v", set)
	}
}

func TestServerPackProblems(t *testing.T) {
	path := packZip(t, map[string]string{"mods/a.jar": "x", "mods/../../fuera.txt": "malo"})
	s := packServer(t, Wanted{Title: "P", File: path})
	if err := s.installPending(context.Background()); err == nil {
		t.Error("una ruta que sale de la carpeta no se acepta")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "mods", "a.jar")); err == nil {
		t.Error("se comprueba todo antes de copiar nada")
	}
	os.Remove(path)
	if err := s.installPending(context.Background()); err == nil || !strings.Contains(err.Error(), path) {
		t.Error(err)
	}
}

// Nunca se llega a abrir el modpack que llena el navegador de pestañas.
func TestGaps(t *testing.T) {
	s := packServer(t, Wanted{})
	put := func(name, text string) {
		p := filepath.Join(s.dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	checker := "mods/" + provider.Checker + "-forge-1.0.2.jar"
	put(provider.CheckerList, `[{"displayName":"FallingTree","pattern":"FallingTree-1.jar","destination":"mods"},{"displayName":"T","pattern":"t.zip","destination":"resourcepacks"}]`)
	if err := s.checkGaps(); err != nil {
		t.Error("sin ese mod no pasa nada:", err)
	}
	put(checker, "x")
	if err := s.checkGaps(); err == nil || !strings.Contains(err.Error(), "FallingTree") {
		t.Error(err)
	}
	put("mods/fallingtree-1.jar", "x")
	if err := s.checkGaps(); err != nil {
		t.Error(err)
	}
	os.Remove(filepath.Join(s.dir, "mods", "fallingtree-1.jar"))
	os.Rename(filepath.Join(s.dir, filepath.FromSlash(checker)), filepath.Join(s.dir, filepath.FromSlash(checker)+parked))
	if err := s.checkGaps(); err != nil {
		t.Error("apagado a propósito se puede iniciar:", err)
	}
}
