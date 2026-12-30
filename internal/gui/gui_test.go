package gui

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

var testList = []provider.Version{{ID: "26.5-snapshot-1", Snapshot: true}, {ID: "26.4.1"}, {ID: "1.21.9"}, {ID: "1.20.6"}}

var testVersions = map[string][]provider.Version{"bedrock": {{ID: "1.26.71.1"}}, "vanilla": testList, "fabric": testList,
	"paper": {{ID: "26.4.1", Beta: true}, {ID: "26.3"}, {ID: "1.21.9"}}}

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
	see(t, u, "26.3", "aún está en pruebas en Paper", "Usa plugins, no mods")
	c.version = "26.4.1"
	c.changed()
	see(t, u, "Paper para la 26.4.1 todavía está en pruebas")
}

func TestChangeType(t *testing.T) {
	u := newTest(t, 1)
	p := u.pages[u.selected]
	paper, _ := provider.Get("paper")
	p.changeType()
	see(t, u, "Vanilla", "Paper", "Fabric", "Tus amigos entran igual")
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
	see(t, u, "¿En qué Minecraft juegas tú?", "¿Quieres que entren los de Bedrock?", "Vanilla")
	c.setEdition(false, true)
	see(t, u, "Tipo de servidor: Paper", "26.3")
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
