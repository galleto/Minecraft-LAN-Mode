package core

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

func jar(t *testing.T, path string, files map[string]string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for n, c := range files {
		w, _ := z.Create(n)
		w.Write([]byte(c))
	}
	z.Close()
	f.Close()
	return path
}

func TestAddFile(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	src := t.TempDir()
	plugin := jar(t, src+"/Cosa-1.jar", map[string]string{"plugin.yml": "name: Cosa\nversion: '1.0'\nmain: a.B\n"})
	if _, err := s.AddFile(plugin); err == nil {
		t.Error("Vanilla no usa plugins")
	}
	s.profile.Provider = "paper"
	if title, err := s.AddFile(plugin); err != nil || title != "Cosa" {
		t.Fatal(title, err)
	}
	// Otra version del mismo, con otro nombre: sustituye a la anterior.
	if _, err := s.AddFile(jar(t, src+"/cosa-nueva.jar", map[string]string{"plugin.yml": "version: 2.0\nname: Cosa\n"})); err != nil {
		t.Fatal(err)
	}
	all := s.Addons()
	if len(all) != 1 || all[0].Version != "2.0" || !all[0].On || all[0].File != "cosa-nueva.jar" {
		t.Fatalf("%+v", all)
	}
	for name, files := range map[string]map[string]string{
		"mod.jar":   {"fabric.mod.json": `{"id":"x","name":"X"}`},
		"neo.jar":   {"META-INF/neoforge.mods.toml": "x"},
		"otro.jar":  {"hola.txt": "x"},
		"mundo.zip": {"plugin.yml": "name: X"},
	} {
		_, err := s.AddFile(jar(t, filepath.Join(src, name), files))
		if err == nil {
			t.Error(name)
		} else if name == "neo.jar" && !strings.Contains(err.Error(), "NeoForge") {
			t.Error(err)
		}
	}
	os.WriteFile(src+"/roto.jar", []byte("x"), 0o644)
	if _, err := s.AddFile(src + "/roto.jar"); err == nil {
		t.Error("archivo roto")
	}
	if len(s.Addons()) != 1 || s.Snapshot().State != Stopped {
		t.Error("los que no valen no deben dejar nada")
	}

	if err := s.SwitchAddon(all[0], false); err != nil || s.Addons()[0].On {
		t.Error("no se apagó", err)
	}
	if err := s.SwitchAddon(all[0], true); err != nil || !s.Addons()[0].On {
		t.Error("no se encendió", err)
	}
	s.state = Running
	if s.SwitchAddon(all[0], false) == nil || s.RemoveAddon(all[0]) == nil {
		t.Error("con el servidor en marcha no")
	}
	s.state = Stopped
	if s.RemoveAddon(Addon{Dir: "plugins", File: "../server.jar"}) == nil {
		t.Error("salió de la carpeta")
	}
	if err := s.RemoveAddon(all[0]); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	if len(s.Addons()) != 0 || s.Snapshot().Err != nil {
		t.Error(s.Addons(), s.Snapshot().Err)
	}
}

func TestJarForBoth(t *testing.T) {
	both := jar(t, t.TempDir()+"/a.jar", map[string]string{"plugin.yml": "name: A", "fabric.mod.json": `{"id":"a"}`})
	for _, kind := range []string{"paper", "fabric", "quilt"} {
		if j, err := readJar(both, provider.AddonsFor(kind)[0]); err != nil || !j.ok {
			t.Error(kind, j, err)
		}
	}
	if j, _ := readJar(both, provider.AddonsFor("neoforge")[0]); j.ok || j.forWhat == "" {
		t.Error(j)
	}
	neo := jar(t, t.TempDir()+"/n.jar", map[string]string{"META-INF/neoforge.mods.toml": "modLoader = \"x\"\n[[mods]]\nmodId = \"cosa\"\nversion=\"${file.jarVersion}\"\ndisplayName = \"Cosa\"\n"})
	if j, _ := readJar(neo, provider.AddonsFor("neoforge")[0]); j.id != "cosa" || j.name != "Cosa" || j.version != "" {
		t.Errorf("%+v", j)
	}
}

func TestOldProperties(t *testing.T) {
	set := DefaultSettings()
	set.Gamemode, set.Difficulty, set.WorldType, set.MOTD = "creative", "hard", "large_biomes", "§aHola\nañádanse"
	for version, want := range map[string][3]string{"1.8": {"1", "3", "largebiomes"}, "1.16.5": {"creative", "hard", "largebiomes"}, "26.4.1": {"creative", "hard", "large_biomes"}} {
		_, s := newTestServer(t, version)
		if _, err := s.UpdateSettings(set); err != nil {
			t.Fatal(err)
		}
		p, _ := config.ReadProperties(filepath.Join(s.dir, "server.properties"))
		if got := [3]string{p["gamemode"], p["difficulty"], p["level-type"]}; got != want {
			t.Error(version, got)
		}
		if back, _ := s.Settings(); back != set {
			t.Errorf("%s: %+v", version, back)
		}
	}
	set.MOTD = "a\nb\nc"
	if set.Validate() == nil {
		t.Error("tres líneas")
	}
}

func TestPackPath(t *testing.T) {
	for p, ok := range map[string]bool{"mods/a.jar": true, "../a": false, "/etc/x": false, "C:/x": false, `a\\..\\b`: false, "": false} {
		if _, err := packPath(p); (err == nil) != ok {
			t.Error(p, err)
		}
	}
}

func TestIcon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.png")
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.NRGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	f, _ := os.Create(path)
	png.Encode(f, img)
	f.Close()
	b, err := ReadIcon(path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(b))
	if err != nil || out.Bounds().Dx() != 64 || out.Bounds().Dy() != 64 {
		t.Fatal(err)
	}
	if r, g, _, _ := out.At(63, 63).RGBA(); r != 0xffff || g != 0 {
		t.Error("color")
	}
	_, s := newTestServer(t, "26.4.1")
	if s.Icon() != nil || s.SetIcon(b) != nil || s.Icon() == nil || s.SetIcon(nil) != nil || s.Icon() != nil {
		t.Error("guardar y quitar")
	}
	os.WriteFile(path, []byte("no"), 0o644)
	if _, err := ReadIcon(path); err == nil {
		t.Error("no es una imagen")
	}
}

func TestRemoveModKeepsCopy(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	s.profile.Provider = "fabric"
	put(t, s.dir, "world/level.dat", "x")
	jar(t, s.dir+"/mods/x.jar", map[string]string{"fabric.mod.json": `{"id":"x","name":"X"}`})
	a := s.Addons()[0]
	if !strings.Contains(s.RemoveAddonText(a), "copia del mundo") {
		t.Error("debe avisar")
	}
	if err := s.RemoveAddon(a); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	if b, _ := s.Backups(); len(b) != 1 || len(s.Addons()) != 0 {
		t.Error(b, s.Addons(), s.Snapshot().Err)
	}
}

// TestRealAddons baja de Modrinth: LANMODE_REAL_ADDONS=1
func TestRealAddons(t *testing.T) {
	if os.Getenv("LANMODE_REAL_ADDONS") == "" {
		t.Skip("usa internet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	wait := func(s *Server, err error) Snapshot {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		<-s.idle()
		if v := s.Snapshot(); v.Err != nil {
			t.Fatal(v.Err)
		}
		t.Log(s.Snapshot().Message)
		return s.Snapshot()
	}
	for _, x := range []struct{ kind, text, slug string }{{"paper", "essentialsx", "essentialsx-spawn"}, {"fabric", "voice chat", "simple-voice-chat"}} {
		_, s := newTestServer(t, "26.4.1")
		s.profile.Provider = x.kind
		dir := provider.AddonsFor(x.kind)[0].Dir
		for _, q := range []string{"", x.text} {
			list, err := provider.SearchAddons(ctx, x.kind, "26.4.1", provider.Query{Dir: dir, Text: q})
			if err != nil || len(list) == 0 {
				t.Fatal(list, err)
			}
			t.Log(x.kind, q, len(list), list[0].Title, list[0].ForEveryone())
			if q != "" {
				for _, a := range list {
					if a.Slug == x.slug {
						wait(s, s.InstallAddon(Wanted{ID: a.ID, Title: a.Title, Dir: dir}))
					}
				}
			}
		}
		all := s.Addons()
		t.Logf("%+v", all)
		if len(all) == 0 {
			t.Fatal("no se instaló nada")
		}
		if v := wait(s, s.UpdateAddons()); !strings.Contains(v.Message, "al día") {
			t.Error(v.Message)
		}
		if len(s.Addons()) != len(all) {
			t.Error("cambió la lista")
		}
	}
}

// TestRealPlugin instala plugins en un Paper de verdad y mira que carguen:
// LANMODE_REAL_PLUGIN es la carpeta de datos (puede traer ya java/).
func TestRealPlugin(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_PLUGIN")
	if data == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_PLUGIN=carpeta")
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	set := DefaultSettings()
	set.RAMMB, set.Port, set.WorldType = 1024, a.FreePort(), "flat"
	s, err := a.Create(CreateOptions{Settings: set, Provider: "paper", Version: "1.21.11", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Delete(s, false)
	if err := s.InstallAddon(Wanted{ID: "sYpvDxGJ", Title: "EssentialsX Spawn", Dir: "plugins"}); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	if v := s.Snapshot(); v.Err != nil || len(s.Addons()) != 2 {
		t.Fatal(v.Err, s.Addons())
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	for began := time.Now(); time.Since(began) < 100*time.Second && s.Snapshot().State != Running; {
		time.Sleep(500 * time.Millisecond)
	}
	lines, _ := s.LogSince(0)
	log := strings.Join(lines, "\n")
	if s.Snapshot().State != Running || !strings.Contains(log, "Enabling EssentialsSpawn") {
		t.Fatalf("%v\n%s", s.Snapshot().Err, log[max(0, len(log)-3000):])
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
}

// TestRealTypes crea e inicia de verdad: LANMODE_REAL_TYPES="forge 1.20.1,vanilla 1.8" y
// LANMODE_DATA=carpeta (puede traer ya java/). Con "+id" instala ademas ese complemento.
func TestRealTypes(t *testing.T) {
	list := os.Getenv("LANMODE_REAL_TYPES")
	if list == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_TYPES")
	}
	a, _, err := Open(os.Getenv("LANMODE_DATA"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	for _, x := range strings.Split(list, ",") {
		x, add, _ := strings.Cut(x, "+")
		kind, version, _ := strings.Cut(x, " ")
		began := time.Now()
		set := DefaultSettings()
		set.RAMMB, set.Port, set.WorldType, set.Gamemode, set.View = 1024, a.FreePort(), "flat", "creative", 4
		o := CreateOptions{Settings: set, Provider: kind, Version: version, AcceptEULA: true}
		if add != "" {
			o.Addons = []Wanted{{ID: add, Title: add, Dir: provider.AddonsFor(kind)[0].Dir}}
		}
		if version == "bedrock" {
			need, err := provider.BedrockModVersion(context.Background(), kind)
			if err != nil {
				t.Fatal(err)
			}
			o.Version, o.Settings.Bedrock = need, true
		}
		if kind == "pack" {
			find := provider.ResolvePack
			if strings.Contains(version, "/") { // un archivo
				find = provider.OpenPack
			}
			pack, err := find(context.Background(), version)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%+v", pack)
			o.Provider, o.Version, o.Pack, o.Settings.RAMMB = pack.ServerType, pack.Game, &Wanted{ID: version, Title: pack.Title, File: pack.Path, Loader: pack.Loader}, 3072
			if pack.Path != "" {
				o.Pack.ID, o.Settings.WorldType, o.Settings.Gamemode = "", "normal", "survival"
			}
		}
		s, err := a.Create(o)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		limit := 150 * time.Second
		if kind == "pack" {
			limit = 9 * time.Minute
		}
		for time.Since(began) < limit {
			time.Sleep(500 * time.Millisecond)
			if st := s.Snapshot().State; st == Running || st == Stopped {
				break
			}
		}
		lines, _ := s.LogSince(0)
		if s.Snapshot().State != Running {
			t.Errorf("%s: %v\n%s", x, s.Snapshot().Err, strings.Join(lines[max(0, len(lines)-25):], "\n"))
			continue
		}
		reply, _ := s.Ask(func() error { return s.Command("list") })
		props, _ := os.ReadFile(filepath.Join(s.dir, "server.properties"))
		t.Logf("%s", props)
		t.Log(x, "en", time.Since(began).Round(time.Second), "|", reply, "|", len(s.Addons()), "complementos")
		for _, a := range s.Addons() {
			t.Logf("%+v", a)
		}
		if port := s.Snapshot().Bedrock; port != 0 { // Geyser termina de abrir despues que Minecraft
			open := false
			for i := 0; i < 120 && !open; i++ {
				time.Sleep(500 * time.Millisecond)
				open = lan.UDPBusy(port) || lan.PortBusy(port)
			}
			lines, _ := s.LogSince(0)
			for _, l := range lines {
				if strings.Contains(strings.ToLower(l), "geyser") {
					t.Log(l)
				}
			}
			t.Log("puerto", port, "UDP", lan.UDPBusy(port), "TCP", lan.PortBusy(port))
			if !open {
				t.Error("Geyser no escucha")
			}
		}
		if f, ok := s.FriendMods(); ok {
			dir, err := s.ExportFriendMods()
			t.Log(f.Text(), dir, err)
			files, _ := filepath.Glob(filepath.Join(dir, "*.mrpack"))
			for _, x := range files {
				z, _ := zip.OpenReader(x)
				r, _ := z.Open("modrinth.index.json")
				b, _ := io.ReadAll(r)
				t.Log(string(b), len(z.File))
			}
		}
		if keep := os.Getenv("LANMODE_KEEP"); keep != "" {
			for _, x := range []string{"config", "logs"} {
				os.CopyFS(filepath.Join(keep, kind, x), os.DirFS(filepath.Join(s.dir, x)))
			}
		}
		s.Stop()
		<-s.idle()
		if err := s.Snapshot().Err; err != nil {
			t.Error(x, "al apagar:", err)
		}
		os.RemoveAll(s.dir)
	}
}

// Forge y NeoForge ponen ademas la clase que escribe.
func TestForgeLog(t *testing.T) {
	const p = "[19:38:10] [Server thread/INFO] [minecraft/DedicatedServer]: "
	if !doneRE.MatchString(p+`Done (2.782s)! For help, type "help"`) || !savedRE.MatchString(p+"Saved the game") {
		t.Error("no reconoce los avisos de Forge")
	}
	if m := presentRE.FindStringSubmatch(p + "Ana joined the game"); m == nil || m[1] != "Ana" {
		t.Error(m)
	}
	for _, fake := range []string{"<Ana> [x] [y]: Done (1s)!", "<Ana> Bob joined the game", "[Ana] [x]: Done (1s)!"} {
		if doneRE.MatchString(p+fake) || presentRE.MatchString(p+fake) {
			t.Error("un jugador puede fingirlo:", fake)
		}
	}
	if l := logline.Parse(p + "<Ana> hola"); l.Text != "<Ana> hola" || l.Level != logline.Chat || l.Hour != "19:38:10" {
		t.Errorf("%+v", l)
	}
}

func TestFriendMods(t *testing.T) {
	_, s := newTestServer(t, "1.21.1")
	if _, ok := s.FriendMods(); ok {
		t.Error("Vanilla no necesita nada")
	}
	s.profile.Provider = "fabric"
	mod := func(file, id string) {
		os.MkdirAll(filepath.Join(s.dir, "mods"), 0o755)
		jar(t, filepath.Join(s.dir, "mods", file), map[string]string{"fabric.mod.json": `{"id":"` + id + `","name":"` + id + `","version":"1"}`})
	}
	mod("voz.jar", "voz")
	mod("solo.jar", "solo")
	mod("off.jar"+parked, "off")
	s.profile.Addons = []installedAddon{{ID: "x", Title: "Solo", File: "solo.jar", ServerOnly: true}}
	f, ok := s.FriendMods()
	if !ok || len(f.Mods) != 1 || f.Text() != "Necesitan Minecraft 1.21.1 con Fabric y este mod: voz." {
		t.Fatalf("%+v %s", f, f.Text())
	}
	s.profile.Addons = append(s.profile.Addons, installedAddon{ID: "v", Title: "Voz", File: "voz.jar"})
	if _, ok := s.FriendMods(); ok {
		t.Error("los opcionales no obligan a nadie")
	}
	s.profile.Addons = s.profile.Addons[:1]
	if _, err := s.ExportFriendMods(); err == nil {
		t.Error("sin iniciar no se sabe la versión de Fabric")
	}
	os.MkdirAll(filepath.Join(s.dir, "libraries/net/fabricmc/fabric-loader/0.17.0"), 0o755)
	dir, err := s.ExportFriendMods()
	if err != nil {
		t.Fatal(err)
	}
	for pattern, want := range map[string][2]string{"*.zip": {"mods/voz.jar", "LEEME.txt"}, "*.mrpack": {"overrides/mods/voz.jar", "modrinth.index.json"}} {
		found, _ := filepath.Glob(filepath.Join(dir, pattern))
		if len(found) != 1 {
			t.Fatal(pattern, found)
		}
		z, err := zip.OpenReader(found[0])
		if err != nil {
			t.Fatal(err)
		}
		if len(z.File) != 2 || z.File[1].Name != want[0] || z.File[0].Name != want[1] {
			t.Error(pattern, z.File)
		}
		r, _ := z.File[0].Open()
		b, _ := io.ReadAll(r)
		if !strings.Contains(string(b), "0.17.0") {
			t.Errorf("%s", b)
		}
		z.Close()
	}
	s.profile.FromPack = &Wanted{ID: "p", Title: "Aventura"}
	if f, ok := s.FriendMods(); !ok || len(f.Mods) != 0 || !strings.Contains(f.Text(), "el modpack Aventura") {
		t.Error(f.Text())
	}
}

func TestFindBridge(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	s.profile.Provider = "fabric"
	for _, name := range []string{"Geyser-Fabric-2.13.0-b1360.jar", "geyser-fabric-Geyser-Fabric-2.9.6-b1133.jar", "Geyser-NeoForge-2.13.0-b1360.jar"} {
		put(t, s.dir, "mods/"+name, "x")
		if s.findPlugin("geyser", "") == "" {
			t.Error(name)
		}
		os.Remove(filepath.Join(s.dir, "mods", name))
	}
}
