package gui

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/sysinfo"
	"github.com/galleto/CraftEnCasa/internal/world"
)

var testList = []provider.Version{{ID: "26.5-snapshot-1", Snapshot: true}, {ID: "26.4.1"}, {ID: "1.21.9"}, {ID: "1.20.6"}}

var testVersions = map[string][]provider.Version{"bedrock": {{ID: "1.26.71.1"}}, "vanilla": testList, "fabric": testList, "neoforge": testList, "forge": testList, "quilt": testList, "purpur": testList, "arclight": testList,
	"paper": {{ID: "26.4.1", Beta: true}, {ID: "26.3"}, {ID: "1.21.9"}}}

func init() {
	fake := []provider.Addon{{ID: "x", Title: "Voz", About: "Para hablar", Author: "Ana", Downloads: 1_500_000, ClientSide: "required"}}
	searchAddons = func(_ context.Context, kind, version string, q provider.Query) ([]provider.Addon, error) {
		if q.Text == "nada" || q.Dir == "" {
			return nil, nil
		}
		return fake, nil
	}
	searchPacks = func(context.Context, provider.Query) ([]provider.Addon, error) { return fake, nil }
	bedrockModVersion = func(context.Context, string) (string, error) { return "1.21.9", nil }
	resolvePack = func(context.Context, string) (provider.Pack, error) {
		return provider.Pack{Title: "Aventura", Version: "2", ServerType: "neoforge", Game: "1.21.9"}, nil
	}
}

func newTest(t *testing.T, servers int) *ui {
	t.Helper()
	a, _, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for range servers {
		if _, err := a.Create(core.CreateOptions{Settings: core.DefaultSettings(), Provider: "vanilla", Version: "26.4.1", AcceptEULA: true}); err != nil {
			t.Fatal(err)
		}
	}
	fy := test.NewTempApp(t)
	// Sin esto, la pagina de crear preguntaria las versiones por internet.
	u := newUI(fy, a, testVersions, func(fn func()) { fn() })
	u.win.Resize(fyne.NewSize(1080, 740))
	if servers == 0 {
		u.create.place(true) // casi todas prueban el formulario
	}
	return u
}

// texts son todos los textos visibles de la ventana, incluidos los cuadros.
func texts(u *ui) string {
	var out []string
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if o == nil || !o.Visible() {
			return
		}
		switch x := o.(type) {
		case *line:
			out = append(out, x.full)
		case *widget.Label:
			out = append(out, x.Text)
		case *widget.Button:
			out = append(out, x.Text)
		case *canvas.Text:
			out = append(out, x.Text)
		case *fyne.Container:
			for _, c := range x.Objects {
				walk(c)
			}
		case fyne.Widget:
			for _, c := range test.WidgetRenderer(x).Objects() {
				walk(c)
			}
		}
	}
	walk(u.win.Content())
	for _, m := range u.modals {
		walk(m.pop.Content)
	}
	return strings.Join(out, "\n")
}

func see(t *testing.T, u *ui, want ...string) {
	t.Helper()
	got := texts(u)
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("no se ve %q en:\n%s", w, got)
		}
	}
}

// tapButton pulsa el ultimo boton visible con ese texto en el cuadro abierto.
func tapButton(t *testing.T, u *ui, label string) {
	t.Helper()
	var found *widget.Button
	for _, o := range test.LaidOutObjects(u.modals[len(u.modals)-1].pop.Content) {
		if b, ok := o.(*widget.Button); ok && b.Text == label {
			found = b
		}
	}
	if found == nil {
		t.Fatalf("no hay botón %q", label)
	}
	test.Tap(found)
}

func TestCreateNeedsEULA(t *testing.T) {
	u := newTest(t, 0)
	see(t, u, "Crea tu primer servidor", "26.4.1", "La última, recomendada", "Marca la casilla")
	u.create.goBtn.btn.Tapped(nil)
	if len(u.app.Servers()) != 0 {
		t.Fatal("creó un servidor sin aceptar la EULA")
	}
	u.create.eula = true
	u.create.changed()
	if u.create.goBtn.btn.off {
		t.Fatal("el botón sigue desactivado")
	}
	u.create.set.Port = 80
	u.create.changed()
	see(t, u, "El puerto debe estar entre")
	if !u.create.goBtn.btn.off {
		t.Error("deja crear con un puerto no válido")
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	u := newTest(t, 2)
	s := u.selected
	os.MkdirAll(filepath.Join(s.Snapshot().Dir, "world"), 0o755)
	os.WriteFile(filepath.Join(s.Snapshot().Dir, "world", "level.dat"), []byte("x"), 0o644)
	u.pages[s].delete()
	see(t, u, "se borran el servidor y su mundo", "No se puede deshacer", "Guardar antes una copia")
	tapButton(t, u, "Cancelar")
	if !u.app.Has(s) || len(u.modals) != 0 {
		t.Fatal("cancelar no canceló")
	}
	u.pages[s].delete()
	tapButton(t, u, "Eliminar para siempre")
	see(t, u, "Copia del mundo:")
	if u.app.Has(s) || u.selected == s || u.selected == nil || len(u.sideRows) != 1 {
		t.Error("la ventana no pasó al otro servidor")
	}
}

func TestSettingsSaveAndDiscard(t *testing.T) {
	u := newTest(t, 1)
	p := u.pages[u.selected]
	p.open(3)
	p.settings.now.Name = "La cueva"
	p.settings.changed()
	see(t, u, "Tienes cambios sin guardar")
	p.settings.now.MaxPlayers = -1
	p.settings.changed()
	if !p.settings.save.Disabled() {
		t.Error("deja guardar ajustes no válidos")
	}
	p.settings.now.MaxPlayers = 5
	p.settings.trySave()
	if set, _ := p.srv.Settings(); set.Name != "La cueva" || set.MaxPlayers != 5 || p.settings.dirty() {
		t.Errorf("no guardó: %+v", set)
	}
	see(t, u, "Ajustes guardados", "La cueva")
}

func TestVersionPicker(t *testing.T) {
	u := newTest(t, 1)
	got := ""
	u.pickVersion(provider.All()[0], "1.21.9", func(id string) { got = id })
	see(t, u, "Última versión", "1.21", "1.20", "Snapshots", "versión actual")
	for _, o := range test.LaidOutObjects(u.modals[0].pop.Content) {
		if e, ok := o.(*widget.Entry); ok {
			test.Type(e, "20.6")
		}
	}
	see(t, u, "1.20.6")
	for _, o := range test.LaidOutObjects(u.modals[0].pop.Content) {
		if p, ok := o.(*press); ok {
			for _, x := range test.LaidOutObjects(p.content) {
				if l, ok := x.(*line); ok && l.full == "1.20.6" {
					p.Tapped(nil)
				}
			}
		}
	}
	if got != "1.20.6" || len(u.modals) != 0 {
		t.Errorf("eligió %q", got)
	}
}

func TestConsoleWindow(t *testing.T) {
	u := newTest(t, 1)
	s := u.selected
	u.detach(s)
	u.detach(s)
	if len(u.consoles) != 1 {
		t.Fatal("debe haber una sola ventana de consola por servidor")
	}
	u.consoles[s].win.Close()
	if len(u.consoles) != 0 {
		t.Error("no se olvidó la ventana cerrada")
	}
}

func TestWrapLine(t *testing.T) {
	text := "una línea bastante larga con ñandúes que no cabe"
	rows := wrapLine(logline.Line{Hour: "10:20:30", Text: text}, 20)
	var parts []string
	for i, r := range rows {
		if len([]rune(r.text)) > 20 || (r.hour != "") != (i == 0) {
			t.Errorf("fila %d: %+v", i, r)
		}
		parts = append(parts, r.text)
	}
	if strings.Join(parts, " ") != text {
		t.Errorf("se perdió texto: %q", parts)
	}
	if n := len(wrapLine(logline.Line{Text: strings.Repeat("x", 45)}, 20)); n != 3 {
		t.Errorf("%d filas", n)
	}
}

// Los nombres largos se recortan: la ventana no puede crecer por ellos.
func TestLongNamesFit(t *testing.T) {
	u := newTest(t, 1)
	set, _ := u.selected.Settings()
	set.Name = strings.Repeat("Ñandú ", 8)
	if _, err := u.selected.UpdateSettings(set); err != nil {
		t.Fatal(err)
	}
	u.refresh()
	for i := range 5 {
		u.pages[u.selected].open(i)
		if m := u.win.Content().MinSize(); m.Width > 980 || m.Height > 640 {
			t.Errorf("la pestaña %d obliga a una ventana de %v", i, m)
		}
	}
	u.openCreate()
	if m := u.win.Content().MinSize(); m.Width > 980 || m.Height > 640 {
		t.Errorf("crear obliga a una ventana de %v", m)
	}
}

func TestImportWorld(t *testing.T) {
	u := newTest(t, 0)
	started := 0
	u.launch = func(*core.Server) { started++ }
	u.create.load(t.TempDir())
	see(t, u, "falta level.dat")

	dir := filepath.Join(t.TempDir(), "isla")
	os.Mkdir(dir, 0o755)
	f, _ := os.Create(filepath.Join(dir, "level.dat"))
	z := gzip.NewWriter(f) // Data{LevelName:"Isla"}
	z.Write([]byte("\x0a\x00\x00\x0a\x00\x04Data\x08\x00\x09LevelName\x00\x04Isla\x00\x00"))
	z.Close()
	f.Close()
	u.create.load(dir)
	see(t, u, "Isla", "el original no se modifica", "versión desconocida")
	if u.create.set.Name != "Isla" {
		t.Errorf("nombre %q", u.create.set.Name)
	}
	u.create.eula = true
	u.create.changed()
	u.create.goBtn.btn.Tapped(nil)
	if len(u.app.Servers()) != 1 || started != 1 || u.selected == nil || !u.selected.HasWorld() || u.create.world != nil {
		t.Error("no creó el servidor con el mundo")
	}
}

func TestCreateType(t *testing.T) {
	u := newTest(t, 0)
	c := u.create
	c.version = "1.20.6"
	paper, _ := provider.Get("paper")
	c.setType(paper)
	see(t, u, "26.3", "aún está en pruebas en Paper", "los plugins solo están en el servidor")
	c.version = "26.4.1"
	c.changed()
	see(t, u, "Paper para la 26.4.1 todavía está en pruebas")
}

func TestChangeType(t *testing.T) {
	u := newTest(t, 1)
	p := u.pages[u.selected]
	paper, _ := provider.Get("paper")
	p.changeType()
	see(t, u, "Vanilla", "Paper", "Fabric", "NeoForge", "el mundo se conserva")
	u.modals[0].close()
	p.confirmChange(paper, "26.4.1")
	see(t, u, "Vas a cambiar de Vanilla 26.4.1 a Paper 26.4.1", "todavía está en pruebas", "Cambiar a Paper")
	tapButton(t, u, "Cancelar")
	if p.srv.Snapshot().Provider != "vanilla" {
		t.Error("cancelar cambió el tipo")
	}
}

func TestBackupsTab(t *testing.T) {
	u := newTest(t, 1)
	p := u.pages[u.selected]
	p.open(4)
	see(t, u, "Todavía no hay copias")
	p.backups.create()
	see(t, u, "todavía no tiene mundo")
	dir := filepath.Join(p.srv.Snapshot().Dir, "world")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "level.dat"), []byte("x"), 0o644)
	p.backups.create()
	see(t, u, "Copia manual", "Copia del mundo guardada", "Restaurar")
	p.backups.restore(p.backups.list[0])
	see(t, u, "antes se guarda una copia del mundo actual")
	tapButton(t, u, "Cancelar")
	p.backups.remove(p.backups.list[0])
	tapButton(t, u, "Borrar la copia")
	see(t, u, "Todavía no hay copias")
}

func TestFirewallNotice(t *testing.T) {
	u := newTest(t, 1)
	p := u.pages[u.selected]
	p.panel.showWall(firewall.Report{State: firewall.Blocked, Name: "ufw"})
	see(t, u, "no deja entrar a tus amigos")
	p.allowWall()
	see(t, u, "solo para tu red local", "No se toca el router")
	tapButton(t, u, "Cancelar")
	p.panel.showWall(firewall.Report{State: firewall.Open, Name: "ufw"})
	if strings.Contains(texts(u), "no deja entrar") {
		t.Error("el aviso no se quitó")
	}
}

func TestFitSize(t *testing.T) {
	for _, c := range []struct{ area, want fyne.Size }{
		{fyne.Size{}, fyne.NewSize(980, 660)},
		{fyne.NewSize(1920, 1040), fyne.NewSize(980, 660)},
		{fyne.NewSize(1366, 728), fyne.NewSize(980, 658)},
		{fyne.NewSize(1093, 582), fyne.NewSize(980, 512)}, // 1366x768 al 125 %
	} {
		if got := fitSize(c.area); got != c.want {
			t.Errorf("%v: %v, no %v", c.area, got, c.want)
		}
	}
}

func TestCreateForBedrock(t *testing.T) {
	u := newTest(t, 0)
	c := u.create
	see(t, u, "¿En qué Minecraft juegas tú?", "¿Quieres que entren los de Bedrock?", "Minecraft normal")
	c.setEdition(false, true)
	see(t, u, "Normal o con plugins", "Con mods", "26.3")
	if !c.set.Bedrock || c.bedrock || c.prov.ID() != "paper" {
		t.Error("Java con Bedrock")
	}
	c.setEdition(true, true)
	see(t, u, "¿Quieres que entren los de Java?")
	c.setEdition(false, false)
	if c.set.Bedrock {
		t.Error("sigue activado")
	}
	c.setEdition(true, true)
	c.eula = true
	c.changed()
	if c.goBtn.btn.off {
		t.Error("no deja crear")
	}
}

func TestPanelOffersBedrock(t *testing.T) {
	u := newTest(t, 1)
	see(t, u, "¿Quieres que entren los de Bedrock?", "Dejarlos entrar")
	u.pages[u.selected].panel.letBedrockIn()
	see(t, u, "pasará de Vanilla a Paper")
	tapButton(t, u, "Cancelar")
}

func TestPureBedrock(t *testing.T) {
	if why := provider.BedrockSystem(); why != "" {
		t.Skip(why)
	}
	u := newTest(t, 0)
	c := u.create
	c.set.Gamemode = "spectator"
	c.setEdition(true, false)
	c.more = true
	c.build()
	see(t, u, "Servidor oficial de Bedrock", "1.26.71.1", "¿Quieres que entren los de Java?", "Lo normal es 19132")
	for _, no := range []string{"Importar mi mundo", "Permitir no premium", "Memoria RAM", "Tipo de mundo", "Espectador"} {
		if strings.Contains(texts(u), no) {
			t.Errorf("sobra %q", no)
		}
	}
	if c.set.NonPremium || c.set.Bedrock || c.set.Gamemode != "survival" {
		t.Errorf("%+v", c.set)
	}
	c.setEdition(false, false)
	if c.prov.ID() != "vanilla" || !c.set.NonPremium || c.set.Port < core.DefaultPort {
		t.Errorf("al volver a Java: %s %+v", c.prov.ID(), c.set)
	}
	c.setEdition(true, false)
	s, err := u.app.Create(core.CreateOptions{Settings: c.set, Provider: "bedrock", Version: "1.26.71.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	u.open(s)
	see(t, u, "Puerto: 191", "De Microsoft", "Bedrock 1.26.71.1")
	u.pages[s].open(3)
	see(t, u, "Eliminar servidor", "Cuentas")
	for _, no := range []string{"Permitir no premium", "Dejar entrar a Bedrock", "Memoria RAM"} {
		if strings.Contains(texts(u), no) {
			t.Errorf("sobra %q", no)
		}
	}
}

func TestAddonsTab(t *testing.T) {
	u := newTest(t, 1)
	p := u.pages[u.selected]
	p.open(addonsIndex)
	see(t, u, "Plugins y mods", "Este servidor es Vanilla", "Con plugins: Paper, recomendado", "Usar mods")
	fabric, _ := provider.Get("fabric")
	p.toType(fabric)
	see(t, u, "Cambiar a Fabric")
	tapButton(t, u, "Cancelar")

	s, err := u.app.Create(core.CreateOptions{Settings: core.DefaultSettings(), Provider: "fabric", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	u.open(s)
	p = u.pages[s]
	p.open(addonsIndex)
	see(t, u, "Todavía no hay mods", "Voz", "1 M descargas", "tus amigos también tienen que instalarlo", "Instalar")
	p.addons.shop.entry.SetText("nada")
	p.addons.shop.search()
	see(t, u, "No hay resultados")

	path := filepath.Join(t.TempDir(), "cosa.jar")
	f, _ := os.Create(path)
	z := zip.NewWriter(f)
	w, _ := z.Create("fabric.mod.json")
	w.Write([]byte(`{"id":"cosa","name":"Cosa rara","version":"3"}`))
	z.Close()
	f.Close()
	if !u.dropped(path) || u.dropped("/un/mundo.zip") {
		t.Error("arrastrar")
	}
	see(t, u, "Cosa rara", "puesto a mano")
	p.addons.remove(p.addons.list[0])
	see(t, u, "Se borrará Cosa rara")
	tapButton(t, u, "Cancelar")
	p.addons.do(s.SwitchAddon(p.addons.list[0], false))
	see(t, u, "apagado")
	u.pickPath("Añadir", "Elige el archivo .jar", world.KindJar, nil)
	see(t, u, "Elige el archivo .jar")
}

func TestCreateWithCatalog(t *testing.T) {
	u := newTest(t, 0)
	c := u.create
	started := 0
	u.launch = func(*core.Server) { started++ }
	see(t, u, "¿Cómo quieres jugar?", "Minecraft normal", "Recomendado. El de siempre", "Con plugins", "Con mods", "Modpack", "Así lo verán tus amigos")
	neo, _ := provider.Get("neoforge")
	c.setType(neo)
	see(t, u, "Programa del servidor", "Fabric · recomendado", "NeoForge", "Quilt", "sus bloques y criaturas desaparecen", "Mods (opcional)", "Elegir mods")
	if !c.set.Fly {
		t.Error("con mods hay que permitir volar")
	}
	c.shop(provider.AddonsFor("neoforge")[0])
	see(t, u, "Marca los que quieras", "Criaturas", "Voz", "Agregar")
	tapButton(t, u, "Agregar")
	see(t, u, "Elegido")
	tapButton(t, u, "Listo")
	if len(c.picks) != 1 || c.picks[0].Dir != "mods" {
		t.Fatalf("%+v", c.picks)
	}
	c.set.MOTD, c.eula, c.wait = "§aHola", true, true
	c.build()
	c.confirm()
	s := u.selected
	if s == nil || started != 0 {
		t.Fatal("debe crearlo sin iniciar")
	}
	if set, _ := s.Settings(); set.MOTD != "§aHola" || s.Snapshot().Provider != "neoforge" {
		t.Errorf("%+v", set)
	}
	if len(u.create.picks) != 0 {
		t.Error("la página no quedó limpia")
	}
}

func TestCreateModpack(t *testing.T) {
	u := newTest(t, 0)
	u.create.set.RAMMB = 2048 // el aviso depende de la memoria, y cada equipo tiene la suya
	u.create.pickPack()
	see(t, u, "Elegir un modpack", "Usar este")
	tapButton(t, u, "Usar este")
	see(t, u, "Aventura 2", "Para NeoForge 1.21.9", "instalar este mismo modpack")
	if most, _ := sysinfo.ServerRAM(sysinfo.MemoryMB()); most >= 5120 && u.create.set.RAMMB != 4096 {
		t.Error("debe subir la memoria sola", u.create.set.RAMMB)
	}
	u.create.set.RAMMB = 2048
	u.create.changed()
	see(t, u, "necesitar 4 GB")
	if u.create.chosen() != "1.21.9" {
		t.Error(u.create.chosen())
	}
	paper, _ := provider.Get("paper")
	u.create.setType(paper)
	if u.create.pack != nil {
		t.Error("al cambiar de tipo se quita el modpack")
	}
}

func TestPackNotInCatalog(t *testing.T) {
	u := newTest(t, 0)
	oldFind, oldOpen, oldResolve := searchPacks, openPack, resolvePack
	defer func() { searchPacks, openPack, resolvePack = oldFind, oldOpen, oldResolve }()
	searchPacks = func(context.Context, provider.Query) ([]provider.Addon, error) { return nil, nil }
	u.create.pickPack()
	see(t, u, "¿No está el que buscabas?", "Tráelo de CurseForge", "Additional Files", "Abrir CurseForge")
	tapButton(t, u, "Usar un archivo")
	see(t, u, "Elige el Server Pack")
	u.modals[len(u.modals)-1].close()

	full := provider.Pack{Title: "DeceasedCraft", Version: "5.5.5", ServerType: "forge", Game: "1.20.6", Path: "/x/Server.zip", Loader: "40.2.0"}
	openPack = func(context.Context, string) (provider.Pack, error) { return full, nil }
	u.create.loadPack("/x/Server.zip")
	see(t, u, "DeceasedCraft 5.5.5", "Para Forge 1.20.6")
	u.create.eula, u.create.wait = true, true
	u.create.run()
	if got := u.app.Servers(); len(got) != 1 || got[0].Snapshot().Provider != "forge" || got[0].Snapshot().Version != "1.20.6" {
		t.Fatal(got)
	}

	openPack = func(context.Context, string) (provider.Pack, error) { return provider.Pack{}, provider.ErrClientPack }
	u.openCreate()
	u.create.loadPack("/x/otro.zip")
	see(t, u, "hace falta el \"Server Pack\"")
	if u.create.pack != nil {
		t.Error("no debe quedar elegido")
	}
}

// Quien solo se sabe el nombre no elige ni el tipo ni la version.
func TestAnyMod(t *testing.T) {
	u := newTest(t, 0)
	oldFind, oldFit, oldPack := findAny, fitMods, resolvePack
	defer func() { findAny, fitMods, resolvePack = oldFind, oldFit, oldPack }()
	findAny = func(context.Context, provider.Query) ([]provider.Addon, error) {
		return []provider.Addon{{ID: "create", Title: "Create", Author: "Ana"}, {ID: "x", Title: "Aventura", Author: "Luis", Pack: true}}, nil
	}
	var asked []string
	fitMods = func(_ context.Context, ids []string) (provider.Fit, error) {
		asked = ids
		if len(ids) > 1 {
			return provider.Fit{}, provider.ErrNoFit
		}
		return provider.Fit{ServerType: "neoforge", Game: "1.21.9"}, nil
	}
	fabric, _ := provider.Get("fabric")
	c := u.create
	c.setType(fabric)
	see(t, u, "¿Ya sabes qué mod o modpack quieres?", "Programa del servidor", "Forge", "Quilt", "CurseForge")
	c.anyMod()
	see(t, u, "Modpack  ·  ")
	tapButton(t, u, "Agregar")
	if c.prov.ID() != "neoforge" || c.chosen() != "1.21.9" || !c.picked("create") {
		t.Fatal(c.prov.ID(), c.chosen(), c.picks)
	}
	see(t, u, "Elegido")
	c.addAny(core.Wanted{ID: "otro", Title: "Otro", Dir: "mods"}, func() { t.Error("no debía agregarse") })
	see(t, u, "funcionen todos juntos")
	if len(asked) != 2 || len(c.picks) != 1 || c.prov.ID() != "neoforge" {
		t.Error("lo que ya estaba se queda", asked, c.picks)
	}
	tapButton(t, u, "Usar este") // el modpack
	see(t, u, "Aventura 2", "Para NeoForge 1.21.9")
}

func TestCatalogSimilar(t *testing.T) {
	u := newTest(t, 0)
	old := findAny
	defer func() { findAny = old }()
	findAny = func(context.Context, provider.Query) ([]provider.Addon, error) {
		return []provider.Addon{{ID: "w", Title: "DeceasedCraft: Wall Stuff"}}, nil
	}
	fabric, _ := provider.Get("fabric")
	u.create.setType(fabric)
	u.create.anyMod()
	if strings.Contains(texts(u), "¿No es lo que buscabas?") {
		t.Error("sin escribir nada no se dice")
	}
	var e *widget.Entry
	for _, o := range test.LaidOutObjects(u.modals[0].pop.Content) {
		if x, ok := o.(*widget.Entry); ok {
			e = x
		}
	}
	e.SetText("DeceasedCraft")
	e.OnSubmitted("")
	see(t, u, "Wall Stuff", "¿No es lo que buscabas?", "Usar un archivo")
}

func TestCurseIsVisible(t *testing.T) {
	u := newTest(t, 0)
	fabric, _ := provider.Get("fabric")
	u.create.setType(fabric)
	see(t, u, "Programa del servidor", "CurseForge", "[Beta]", "como DeceasedCraft")
	u.create.showCurse()
	see(t, u, "Está en pruebas", "Additional Files")
	tapButton(t, u, "Usar un archivo")
	see(t, u, "Elige el Server Pack")
	u.modals[len(u.modals)-1].close()
	u.create.pickPack()
	tapButton(t, u, "Traer de CurseForge [Beta]")
	see(t, u, "Está en pruebas")
}

func TestIncompletePack(t *testing.T) {
	u := newTest(t, 0)
	old := resolvePack
	defer func() { resolvePack = old }()
	resolvePack = func(context.Context, string) (provider.Pack, error) {
		return provider.Pack{Title: "Better MC", ServerType: "forge", Game: "1.20.6", Missing: []string{"FallingTree", "FTB Quests"}}, nil
	}
	u.create.pickPack()
	tapButton(t, u, "Usar este")
	see(t, u, "Este modpack está incompleto", "A Better MC le faltan 2 mods", "FallingTree, FTB Quests", "Usar un archivo")
	if u.create.pack != nil {
		t.Error("no debe quedar elegido")
	}
}

func TestCursePack(t *testing.T) {
	u := newTest(t, 0)
	oldFind, oldCurse, oldOn, oldResolve := searchPacks, resolveCurse, curseOn, resolvePack
	defer func() { searchPacks, resolveCurse, curseOn, resolvePack = oldFind, oldCurse, oldOn, oldResolve }()
	curseOn = func() bool { return true }
	asked := ""
	searchPacks = func(_ context.Context, q provider.Query) ([]provider.Addon, error) {
		asked = q.Text
		return []provider.Addon{{ID: "7", Title: "DeceasedCraft", Author: "Ana", Curse: true, Page: "https://www.curseforge.com/x"}}, nil
	}
	resolveCurse = func(context.Context, string) (provider.Pack, error) {
		return provider.Pack{Title: "DeceasedCraft", Version: "v5.5.5", ServerType: "forge", Game: "1.20.6", Curse: "7/70", Page: "https://www.curseforge.com/x"}, nil
	}
	u.create.pickPack()
	see(t, u, "DeceasedCraft", "CurseForge")
	tapButton(t, u, "Usar este")
	see(t, u, "DeceasedCraft v5.5.5", "Para Forge 1.20.6")
	u.create.eula, u.create.wait = true, true
	u.create.run()
	if len(u.app.Servers()) != 1 {
		t.Fatal("no se creó")
	}

	// Si el autor no deja bajarlo, se dice como hacerlo.
	resolveCurse = func(context.Context, string) (provider.Pack, error) {
		return provider.Pack{}, &provider.BlockedError{Title: "Otro", Page: "https://www.curseforge.com/otro"}
	}
	u.openCreate()
	u.create.pickPack()
	tapButton(t, u, "Usar este")
	see(t, u, "Este modpack se baja de su página", "Usar un archivo")
	u.modals[len(u.modals)-1].close()

	// Del incompleto de Modrinth se pasa al completo.
	u.create.packMissing(provider.Pack{Title: "Better MC [FORGE] - BMC4", Missing: []string{"a"}})
	tapButton(t, u, "Buscar el completo")
	if asked != "Better MC" {
		t.Error(asked)
	}
}

func TestSpans(t *testing.T) {
	got := spans("hola §aver§lde§r gris")
	if len(got) != 4 || got[1].text != "ver" || got[1].color != rgb(0x55FF55) || !got[2].bold || got[3].color != rgb(0xAAAAAA) {
		t.Errorf("%+v", got)
	}
	if toGame("&aHola & adiós &zz") != "§aHola & adiós &zz" || toTyped("§aHola") != "&aHola" {
		t.Error("códigos")
	}
}

func TestBedrockWithMods(t *testing.T) {
	u := newTest(t, 0)
	c := u.create
	c.setEdition(true, true)
	see(t, u, "Normal o con plugins", "Con mods")
	fabric, _ := provider.Get("fabric")
	c.setType(fabric)
	see(t, u, "Fabric · recomendado", "NeoForge", "no se pueden instalar mods de Java", "La única con la que pueden entrar", "Elegir mods")
	if c.chosen() != "1.21.9" {
		t.Errorf("versión %q", c.chosen())
	}
	asked := provider.Query{}
	old := searchAddons
	defer func() { searchAddons = old }()
	searchAddons = func(_ context.Context, _, _ string, q provider.Query) ([]provider.Addon, error) {
		asked = q
		return nil, nil
	}
	c.shop(provider.AddonsFor("fabric")[0])
	if !asked.ServerOnly {
		t.Error("debe ofrecer solo mods del servidor")
	}
	u.modals[0].close()
	c.setEdition(false, true)
	if c.prov.ID() != "fabric" || !c.set.Bedrock {
		t.Error("debe seguir con mods")
	}
	c.setEdition(false, false)
	see(t, u, "Modpack")
}

func TestFriendsCard(t *testing.T) {
	u := newTest(t, 0)
	s, err := u.app.Create(core.CreateOptions{Settings: core.DefaultSettings(), Provider: "fabric", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	dir := s.Snapshot().Dir
	os.MkdirAll(filepath.Join(dir, "mods"), 0o755)
	os.MkdirAll(filepath.Join(dir, "libraries/net/fabricmc/fabric-loader/0.17.0"), 0o755)
	os.WriteFile(filepath.Join(dir, "mods", "voz.jar"), []byte("x"), 0o644)
	u.open(s)
	see(t, u, "Tus amigos necesitan los mismos mods", "Ver los mods")
	u.pages[s].open(addonsIndex)
	see(t, u, "Lo que necesitan tus amigos", "este mod: voz", "no lo deja entrar")
	u.pages[s].exportMods()
	see(t, u, "Mods para tus amigos", ".mrpack", "Abrir la carpeta")
}

func TestReport(t *testing.T) {
	u := newTest(t, 1)
	u.report(u.selected)
	see(t, u, "Reportar un problema", "La app no envía nada sola", "**Equipo**", "Abrir en GitHub")
	tapButton(t, u, "Copiar")
	if got := u.fy.Clipboard().Content(); !strings.Contains(got, "**Servidor**") {
		t.Error(got)
	}
}

func TestPlace(t *testing.T) {
	u := newTest(t, 0)
	c := u.create
	c.set.Name = "La cueva"
	c.place(false)
	see(t, u, "Crea tu primer servidor", core.PlaceAsk, core.PlaceLocal, core.PlaceRemote, core.RemoteSoon)
	cards := func() (all []*press) {
		for _, o := range test.LaidOutObjects(c.root) {
			if p, ok := o.(*press); ok {
				all = append(all, p)
			}
		}
		return
	}()
	if len(cards) < 2 {
		t.Fatalf("%d tarjetas", len(cards))
	}
	cards[1].Tapped(nil)
	see(t, u, core.RemoteLimits, core.PlaceRemote)
	if !c.placed || !c.set.Remote || !c.set.Whitelist || c.set.Bedrock || c.pure() {
		t.Fatal("no quedó como servidor a distancia")
	}
	c.setEdition(provider.BedrockSystem() == "", false)
	c.place(false)
	if c.set.Remote || !c.set.Whitelist {
		t.Fatal("al volver no debe quedar a distancia")
	}
	c.setEdition(false, false)
	cards[0].Tapped(nil)
	see(t, u, core.EditionAsk)
	if !c.placed || c.set.Name != "La cueva" {
		t.Error("volver a elegir no debe borrar lo escrito", c.set.Name)
	}
	c.eula, c.wait = true, true
	c.changed()
	c.run()
	if len(u.app.Servers()) != 1 || c.placed {
		t.Error("el siguiente servidor debe volver a preguntar")
	}
}

func TestFlavors(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range flavors {
		if f.name == "" || seen[f.name] {
			t.Errorf("nombre repetido o vacío: %q", f.name)
		}
		seen[f.name] = true
		for _, row := range cookie {
			for _, r := range row {
				if _, ok := f.dough[r]; r != '.' && !ok {
					t.Fatalf("%s no tiene el color %q", f.name, r)
				}
			}
		}
	}
	if got := flavors[0].dough['b']; got != rgb(0xDB9450) {
		t.Error("el logo cambió de color", got)
	}
	img := drawRemote()
	for y, row := range rack {
		if len(row) != 12 || img.NRGBAAt(28, 1+y).A == 0 {
			t.Error("el servidor no cabe en el dibujo", y)
		}
	}
}

// TestPlaceShots guarda como se ve: LANMODE_PLACE_SHOTS=carpeta.
func TestPlaceShots(t *testing.T) {
	dir := os.Getenv("LANMODE_PLACE_SHOTS")
	if dir == "" {
		t.Skip("solo a mano")
	}
	t.Setenv("LANMODE_SHOTS", dir)
	u := newTest(t, 0)
	u.win.Resize(fyne.NewSize(1080, 740))
	u.create.place(false)
	shot(t, u, "eleccion")
	u.win.Resize(fyne.NewSize(820, 560))
	shot(t, u, "eleccion-chica")
	u.win.Resize(fyne.NewSize(1080, 740))
	remoteLook = func(context.Context) core.RemoteAnswer {
		return core.RemoteAnswer{Title: "Tu internet podría servir", Text: "Tienes la conexión más nueva, la IPv6, pero solo podrán entrar por ahí los amigos que también la tengan. Falta comprobarlo desde fuera."}
	}
	u.tryRemote()
	shot(t, u, "prueba-1")
	u.closeTop()
	f := &fakeRemote{closed: make(chan bool, 1), s: cookieremote.Status{Until: time.Now().Add(10 * time.Minute), Links: []cookieremote.Link{{URL: "http://[2001:db8:12:34:56:78:9a:bc]:43210/ABCDEFGHJKLM", V6: true}}}}
	u.showRemote(f, nil)
	shot(t, u, "prueba-2")
	u.closeTop()
	f.s.Outside, f.s.V6 = true, true
	u.showRemote(f, nil)
	shot(t, u, "prueba-3")
	u.closeTop()
	u.win.Resize(fyne.NewSize(1080, 740))
	u.create.place(true)
	shot(t, u, "formulario")
	u.win.Resize(fyne.NewSize(980, 1180))
	u.create.setEdition(false, true)
	shot(t, u, "java-con-bedrock")
	fabric, _ := provider.Get("fabric")
	u.create.setType(fabric)
	shot(t, u, "mods-con-bedrock")
	u.create.placeFar()
	shot(t, u, "lejos-crear")
	u.create.setEdition(true, false)
	shot(t, u, "bedrock-beta")
	u.create.setEdition(false, false)
	u.create.place(true)
	row := hbox(26)
	for _, f := range flavors {
		row.Add(vbox(8, pixels(drawCookie(f), 128), container.NewCenter(tag(f.name, 16, colText, true))))
	}
	sheet := &ui{win: u.fy.NewWindow("")}
	sheet.win.SetPadded(false)
	sheet.win.SetContent(container.NewStack(canvas.NewRectangle(colBack), container.NewCenter(vbox(30, row, container.NewCenter(pixels(drawRemote(), 160))))))
	sheet.win.Resize(fyne.NewSize(1000, 440))
	shot(t, sheet, "sabores")
}

type fakeRemote struct {
	s      cookieremote.Status
	closed chan bool
}

func (f *fakeRemote) Status() cookieremote.Status { return f.s }
func (f *fakeRemote) Close()                      { f.closed <- true }

func TestTryRemote(t *testing.T) {
	look, start := remoteLook, startRemote
	defer func() { remoteLook, startRemote = look, start }()
	a := core.RemoteAnswer{Verdict: core.RemoteNo, Title: "No hay manera", Text: "Llama a tu compañía"}
	remoteLook = func(context.Context) core.RemoteAnswer { return a }
	u := newTest(t, 0)
	u.create.place(false)
	see(t, u, core.RemoteTryAsk, core.RemoteTry)
	u.tryRemote()
	see(t, u, "No hay manera", "Llama a tu compañía")
	tapButton(t, u, "Entendido")
	a = core.RemoteAnswer{Title: "Podría servir"}
	f := &fakeRemote{closed: make(chan bool, 1), s: cookieremote.Status{Until: time.Now().Add(time.Minute), Links: []cookieremote.Link{{URL: "http://[2001:db8::5]:4000/abc", V6: true}}}}
	startRemote = func(context.Context, func()) (remoteTest, error) { return f, nil }
	u.tryRemote()
	see(t, u, "Podría servir", "10 minutos")
	tapButton(t, u, core.RemoteStart)
	see(t, u, "Esperando a que alguien abra el enlace", "http://[2001:db8::5]:4000/abc", "Se cierra sola en")
	tapButton(t, u, "Copiar el enlace")
	if u.fy.Clipboard().Content() != f.s.Links[0].URL || u.remote == nil {
		t.Error("no copió el enlace")
	}
	tapButton(t, u, "Terminar la prueba")
	select {
	case <-f.closed:
	case <-time.After(time.Second):
		t.Error("la entrada quedó abierta")
	}
	if len(u.modals) != 0 || u.remote != nil {
		t.Error("no terminó")
	}
	startRemote = func(context.Context, func()) (remoteTest, error) { return nil, errors.New("no hay camino") }
	u.runRemote()
	see(t, u, "No hay camino")
}

func TestSwitchLanguage(t *testing.T) {
	defer idioma.SetEnglish(false)
	u := newTest(t, 0)
	u.switchLanguage()
	if !idioma.English() || u.create == nil || len(u.pages) != 0 {
		t.Error("no se dibujó otra vez en inglés")
	}
	u.switchLanguage()
	if idioma.English() {
		t.Error("no volvió al español")
	}
}

// Los iconos del pie no llevan texto: al pasar el mouse sale su nombre y al pulsarlos abren lo suyo.
func TestFootIcons(t *testing.T) {
	u := newTest(t, 1)
	for name, icon := range siteIcons {
		img := canvas.NewImageFromResource(icon)
		img.SetMinSize(fyne.NewSize(24, 24))
		drawn, seen := software.Render(img, lanTheme{}), 0
		for x := range 24 {
			for y := range 24 {
				if r, _, _, a := drawn.At(x, y).RGBA(); a > 0xC000 && r > 0xA000 {
					seen++
				}
			}
		}
		if seen < 100 || seen > 500 {
			t.Errorf("el icono de %s no se dibuja bien: %d puntos", name, seen)
		}
	}
	size := u.win.Canvas().Size()
	found := map[string]bool{}
	for x := float32(4); x < 262; x += 6 {
		for y := size.Height - 90; y < size.Height; y += 6 {
			test.MoveMouse(u.win.Canvas(), fyne.NewPos(x, y))
			for _, name := range []string{"Discord", "GitHub", "Reportar un problema"} {
				if strings.Contains(texts(u), name) {
					found[name] = true
				}
			}
		}
	}
	test.MoveMouse(u.win.Canvas(), fyne.NewPos(600, 300))
	if len(found) != 3 || strings.Contains(texts(u), "Discord") || strings.Contains(texts(u), "Instagram") {
		t.Errorf("nombres vistos: %v", found)
	}
}
