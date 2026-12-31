package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/galleto/CraftEnCasa/internal/backup"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/world"
)

var testVersions = []provider.Version{
	{ID: "26.5-snapshot-1", Snapshot: true}, {ID: "26.4.1"}, {ID: "26.1"}, {ID: "1.21.11"}, {ID: "1.21"},
	{ID: "1.20.6-rc1", Snapshot: true}, {ID: "1.20.6"}, {ID: "1.20.1"},
}

func newTest(t *testing.T) *ui {
	t.Helper()
	app, _, err := core.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := newUI(app, Options{})
	for _, p := range provider.All() {
		u.versions[p.ID()] = testVersions
	}
	u.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return u
}

func (u *ui) press(keys ...string) {
	codes := map[string]rune{"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "pgup": tea.KeyPgUp}
	for _, k := range keys {
		if c, ok := codes[k]; ok {
			u.Update(tea.KeyPressMsg{Code: c})
			continue
		}
		for _, r := range k {
			u.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

func (u *ui) see(t *testing.T, want ...string) {
	t.Helper()
	got := ansi.Strip(u.render())
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("no se ve %q en:\n%s", w, got)
		}
	}
}

func testServer(t *testing.T, u *ui) *core.Server {
	t.Helper()
	s, err := u.app.Create(core.CreateOptions{Settings: core.DefaultSettings(), Provider: "vanilla", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPickVersionWithArrows(t *testing.T) {
	u := newTest(t)
	u.press("enter")
	u.see(t, core.PlaceAsk, "❯ Servidor local", "Servidor a distancia", "en pruebas")
	u.press("down", "enter")
	u.see(t, "¿En qué Minecraft juegas tú?")
	u.press("enter", "enter")
	if c := u.top().(*create); !c.set.Remote || c.pure() {
		t.Error("no quedó a distancia")
	}
	u.see(t, "solo entra quien tú agregues")
	u.press("esc", "enter")
	u.press("enter")
	u.see(t, "¿En qué Minecraft juegas tú?", "❯ Java", "Bedrock")
	u.press("enter", "enter")
	u.see(t, "Crear e iniciar", "última (26.4.1)")
	u.press("down", "down", "down", "enter")
	u.see(t, "❯ Última versión (recomendada)")
	u.press("down", "enter")
	u.see(t, "❯ 26.x", "1.21", "1.20")
	u.press("down", "enter", "down", "enter") // familia 1.21, segunda version
	if c := u.top().(*create); c.version != "1.21" {
		t.Errorf("versión %q", c.version)
	}
}

func TestSearchVersions(t *testing.T) {
	u := newTest(t)
	u.press("enter", "enter", "enter", "enter", "down", "down", "down", "enter", "1.20.6")
	rows := u.top().(*versionScreen).menu.shown()
	if len(rows) != 2 || rows[0].label != "1.20.6" || !strings.Contains(rows[1].value, "snapshot") {
		t.Fatalf("resultados: %+v", rows)
	}
	u.press("esc") // borra la busqueda sin salir
	u.see(t, "Última versión (recomendada)")
	u.press("zzz")
	u.see(t, "No hay resultados con «zzz»")
}

func TestEscAlwaysGoesBack(t *testing.T) {
	u := newTest(t)
	s := testServer(t, u)
	u.press("enter")
	u.see(t, "Iniciar", "Cambiar versión")
	u.push(newConsole(u, s))
	u.see(t, "Esc volver al menú sin detener el servidor")
	for range 10 {
		if len(u.stack) == 1 {
			break
		}
		u.press("esc")
	}
	if len(u.stack) != 1 {
		t.Error("Esc no llegó al inicio")
	}
	u.press("esc")
	u.see(t, "¿Cerrar la app?")
}

func TestNoCreateWithoutEULA(t *testing.T) {
	u := newTest(t)
	u.press("enter", "enter", "enter", "enter", "enter")
	u.see(t, "aka.ms/MinecraftEULA", "❯ No acepto, volver")
	u.press("enter")
	if n := len(u.app.Servers()); n != 0 {
		t.Errorf("se crearon %d servidores", n)
	}
}

func TestSettingsAskBeforeLosingChanges(t *testing.T) {
	u := newTest(t)
	testServer(t, u)
	set, _ := u.app.Servers()[0].Settings()
	saved := core.Settings{}
	u.push(newSettings(u, set, false, func(s core.Settings) tea.Cmd { saved = s; u.pop(); return nil }))
	u.press("down", "down", "down", "down", "right") // dificultad: normal -> dificil
	u.press("esc")
	u.see(t, "no los has guardado")
	u.press("enter")
	if saved.Difficulty != "hard" {
		t.Errorf("guardado: %+v", saved)
	}
}

func TestDowngradeWarning(t *testing.T) {
	u := newTest(t)
	s := newServerScreen(u, testServer(t, u))
	u.push(s)
	s.changeVersion()
	u.press("1.20.1", "enter")
	u.see(t, "Vas a cambiar de Vanilla 26.4.1 a Vanilla 1.20.1", "❯ Cancelar")
}

func TestLogLinesAreHarmless(t *testing.T) {
	if got := logline.Clean("[10:00:00 INFO]: <a> \x1b[2J\x1b]0;x\x07hola\tñ\u009b"); got != "[10:00:00 INFO]: <a> hola    ñ" {
		t.Errorf("%q", got)
	}
}

// Ninguna pantalla puede salirse de la ventana, sea cual sea su tamaño.
func TestFitsAnyWindow(t *testing.T) {
	u := newTest(t)
	s := testServer(t, u)
	set, _ := s.Settings()
	risky := &world.World{Info: world.Info{Name: "Mi mundo", Version: "26.4.1", DataVersion: 5141, HasOwner: true, Mods: []string{"fabric"}, ServerType: "Paper", Size: 5 << 20}}
	b := &browser{u: u, dirs: []string{"/una/carpeta/de/nombre/largo/" + strings.Repeat("x", 90)}}
	b.show([]world.Place{{Path: "/a", Label: strings.Repeat("mundo ", 30), Kind: world.KindWorld}, {Path: "/b", Label: "b.zip", Kind: world.KindZip}, {Path: "/c", Label: "c", Kind: world.KindDir}}, nil)
	screens := []screen{b, &deleteScreen{u: u, srv: s, copy: true}, &deleteScreen{u: u, srv: s, busy: true},
		&importing{u: u, done: 5, total: 10}, &create{u: u, prov: provider.All()[0], set: set, world: risky, version: "1.20.6"},
		newHome(u), newServerScreen(u, s), newConsole(u, s), newSettings(u, set, false, nil),
		&create{u: u, prov: provider.All()[1], set: set}, backupsFull(u, s), &backupsScreen{u: u, srv: s}, newDialog(u, "x", strings.Repeat("texto largo ", 40), item{label: "vale"}),
		newPrompt(u, "x", "pregunta", "", nil), &addonsScreen{u: u, srv: s}, &foundScreen{a: &addonsScreen{u: u, srv: s}},
		&foundScreen{a: &addonsScreen{u: u, srv: s}, ready: true, list: []provider.Addon{{ID: "a", Title: strings.Repeat("ñ", 90), About: strings.Repeat("largo ", 40)}}}}
	for _, ascii := range []bool{false, true} {
		u.opts.ASCII = ascii
		for _, sc := range screens {
			u.stack = []screen{newHome(u), sc}
			for _, size := range [][2]int{{20, 5}, {40, 14}, {44, 15}, {80, 24}, {200, 60}} {
				u.w, u.h = size[0], size[1]
				out := u.render()
				if u.w >= minWidth && (lipgloss.Height(out) > u.h || lipgloss.Width(out) > u.w) {
					t.Errorf("%T en %v ocupa %dx%d", sc, size, lipgloss.Width(out), lipgloss.Height(out))
				}
				if ascii && strings.ContainsFunc(out, func(r rune) bool { return r > 127 }) {
					t.Errorf("%T tiene símbolos en modo ASCII", sc)
				}
			}
		}
	}
}

func TestNeedsASCII(t *testing.T) {
	env := func(kv ...string) func(string) string {
		return func(k string) string {
			for i := 0; i < len(kv); i += 2 {
				if kv[i] == k {
					return kv[i+1]
				}
			}
			return ""
		}
	}
	if needsASCII(env("LANG", "es_MX.UTF-8")) || needsASCII(env()) {
		t.Error("UTF-8 admite símbolos")
	}
	if !needsASCII(env("LANG", "C")) || !needsASCII(env("TERM", "linux", "LANG", "es_ES.UTF-8")) {
		t.Error("debería usar ASCII")
	}
}

func TestDeleteFromMenu(t *testing.T) {
	u := newTest(t)
	s := testServer(t, u)
	d := &deleteScreen{u: u, srv: s, copy: true}
	u.push(newServerScreen(u, s))
	u.push(d)
	u.see(t, "se borran el servidor y su mundo", "No se puede deshacer", "❯ Cancelar")
	u.press("enter")
	if !u.app.Has(s) || u.top() == screen(d) {
		t.Fatal("Enter por defecto debe cancelar")
	}
	u.push(d)
	u.press("down") // sin mundo no hay copia que ofrecer
	u.see(t, "❯ ✗ Eliminar para siempre")
	_, cmd := u.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	var run func(tea.Msg)
	run = func(m tea.Msg) {
		if batch, ok := m.(tea.BatchMsg); ok {
			for _, c := range batch {
				run(c())
			}
			return
		}
		u.Update(m)
	}
	run(cmd())
	if u.app.Has(s) || len(u.stack) != 1 {
		t.Error("no se eliminó o no volvió al inicio")
	}
}

func backupsFull(u *ui, s *core.Server) *backupsScreen {
	b := &backupsScreen{u: u, srv: s, read: true}
	for i := range 30 {
		b.list = append(b.list, core.Backup{Path: strings.Repeat("x", i+1), Size: 5 << 20, Meta: backup.Meta{Reason: strings.Repeat("antes de cambiar ", 8), Provider: "paper"}})
	}
	return b
}

func TestTypeKeepsVersion(t *testing.T) {
	u := newTest(t)
	u.versions["paper"] = []provider.Version{{ID: "26.4.1", Beta: true}, {ID: "26.1"}, {ID: "1.21"}}
	u.press("enter", "enter", "enter", "enter")
	c := u.top().(*create)
	c.version = "1.20.1"
	paper, _ := provider.Get("paper")
	c.setType(paper)
	if c.chosen() != "26.1" {
		t.Errorf("Paper no tiene la 1.20.1 y la 26.4.1 está en pruebas; eligió %q", c.chosen())
	}
	u.see(t, "26.1 (recomendada)", "Paper: ")
	c.version = "26.4.1"
	u.see(t, "todavía está en pruebas")
}

func TestChangeType(t *testing.T) {
	u := newTest(t)
	s := newServerScreen(u, testServer(t, u))
	u.push(s)
	s.changeType()
	u.see(t, "Tipo de servidor", "❯ ● Vanilla", "Paper", "Fabric")
	u.press("down", "enter") // la 26.4.1 tambien existe en Paper: no pregunta
	u.see(t, "Vas a cambiar de Vanilla 26.4.1 a Paper 26.4.1", "❯ Cancelar", "Cambiar a Paper")
}

func TestBackupsMenu(t *testing.T) {
	u := newTest(t)
	srv := testServer(t, u)
	dir := srv.Snapshot().Dir
	os.MkdirAll(filepath.Join(dir, "world"), 0o755)
	os.WriteFile(filepath.Join(dir, "world", "level.dat"), []byte("x"), 0o644)
	if _, err := srv.Backup(); err != nil {
		t.Fatal(err)
	}
	u.push(newServerScreen(u, srv))
	b := &backupsScreen{u: u, srv: srv}
	u.push(b)
	u.Update(b.load()())
	u.see(t, "Hacer una copia ahora", "copia manual")
	u.press("down", "enter")
	u.see(t, "Restaurar esta copia", "Borrar esta copia")
	u.press("enter")
	u.see(t, "antes se guarda una copia", "❯ Cancelar")
	u.press("esc", "enter", "down", "enter", "enter") // borrar, pero cancelando
	if l, _ := srv.Backups(); len(l) != 1 {
		t.Fatal("borró sin confirmar")
	}
}

func TestCreateForBedrock(t *testing.T) {
	if why := provider.BedrockSystem(); why != "" {
		t.Skip(why)
	}
	u := newTest(t)
	u.versions["paper"] = []provider.Version{{ID: "26.4.1"}, {ID: "1.20.1"}}
	u.versions["bedrock"] = []provider.Version{{ID: "1.26.71.1"}}
	u.press("enter", "enter", "down", "enter")
	c := u.top().(*create)
	u.see(t, "¿Entran los de Java?", "no (se elige ahora", "servidor oficial de Bedrock", "1.26.71.1")
	if !c.pure() || c.set.Bedrock || c.set.NonPremium || c.set.Port < core.DefaultBedrockPort || c.set.Port >= core.DefaultPort {
		t.Errorf("Bedrock puro: %+v", c.set)
	}
	u.press("down", "down", "down", "enter")
	u.see(t, "¿Entran los de Java?", "Paper: ")
	if !c.set.Bedrock || c.prov.ID() != "paper" {
		t.Errorf("%+v", c.set)
	}
	c.version = "1.20.1"
	u.press("up", "up", "up", "enter")
	u.see(t, "necesita Minecraft 1.20.5")
	u.press("esc", "enter", "enter", "enter", "enter", "down", "down", "down", "down", "enter")
	if c = u.top().(*create); !c.set.Bedrock || c.prov.ID() != "paper" {
		t.Errorf("Java con Bedrock: %+v %s", c.set, c.prov.ID())
	}
	u.see(t, "¿Entran los de Bedrock?", "sí (celular")
}

func TestOfferBedrock(t *testing.T) {
	u := newTest(t)
	u.push(newServerScreen(u, testServer(t, u)))
	u.press("down", "down", "enter")
	u.see(t, "Dejar entrar a Bedrock", "pasará de Vanilla a Paper", "Volver")
}

func TestAddons(t *testing.T) {
	old := searchAddons
	defer func() { searchAddons = old }()
	searchAddons = func(_ context.Context, kind, version string, q provider.Query) ([]provider.Addon, error) {
		return []provider.Addon{{ID: "x", Title: "Voz " + q.Text, About: "Para hablar", Downloads: 1_500_000, ClientSide: "required"}}, nil
	}
	u := newTest(t)
	srv, err := u.app.Create(core.CreateOptions{Settings: core.DefaultSettings(), Provider: "fabric", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	u.push(newServerScreen(u, srv))
	u.see(t, "Mods", "buscar, instalar o quitar")
	a := &addonsScreen{u: u, srv: srv}
	u.push(a)
	u.see(t, "Todavía no hay mods", "Buscar mods", "Añadir un archivo .jar")
	u.press("enter")
	u.see(t, "¿Qué mod buscas?")
	u.pop()
	u.Update(a.search("mods", "chat")())
	u.see(t, "Voz chat", "Para hablar")
	u.press("enter")
	u.see(t, "1 M descargas", "Tus amigos también tienen que instalarlo", "❯ Instalar")
	u.press("down", "enter", "esc")
	dir := filepath.Join(srv.Snapshot().Dir, "mods")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "cosa.jar"), nil, 0o644)
	a.seen = ""
	u.see(t, "cosa")
	u.press("down", "down", "enter")
	u.see(t, "Lo que necesitan tus amigos", "este mod: cosa", "Crear archivo")
	u.press("esc", "down", "enter", "enter")
	if l := srv.Addons(); len(l) != 1 || l[0].On {
		t.Fatalf("no se apagó: %+v", l)
	}
	u.see(t, "apagado")
}

func TestBedrockWithMods(t *testing.T) {
	old := bedrockModVersion
	defer func() { bedrockModVersion = old }()
	bedrockModVersion = func(context.Context, string) (string, error) { return "26.4.1", nil }
	u := newTest(t)
	u.versions["paper"] = []provider.Version{{ID: "26.3"}}
	u.versions["fabric"] = []provider.Version{{ID: "26.5"}, {ID: "26.4.1"}}
	c := &create{u: u, set: core.DefaultSettings()}
	c.set.Bedrock = true
	paper, _ := provider.Get("paper")
	c.setType(paper)
	u.push(c)
	pickType(u, "paper", true, c.setType)
	u.see(t, "Paper", "Fabric", "NeoForge", "no se pueden instalar mods")
	if n := len(u.top().(*dialog).menu.items); n != 3 {
		t.Errorf("%d tipos", n)
	}
	u.pop()
	fabric, _ := provider.Get("fabric")
	c.update(c.setType(fabric)())
	if c.chosen() != "26.4.1" {
		t.Errorf("versión %q", c.chosen())
	}
	u.see(t, "la única con mods y Bedrock", "no se pueden instalar mods de Java")
}

func TestReport(t *testing.T) {
	u := newTest(t)
	u.report(testServer(t, u))
	u.see(t, "¿Qué hacías y qué pasó?")
	for _, r := range "falla" {
		u.press(string(r))
	}
	u.press("enter")
	u.see(t, "Reporte listo", "no envía nada sola", "Copiar el reporte")
	b, err := os.ReadFile(filepath.Join(u.app.DataDir(), "reporte.txt"))
	if err != nil || !strings.Contains(string(b), "falla") {
		t.Error(err, string(b))
	}
	u.press("down", "enter")
	if _, ok := u.top().(*dialog); ok {
		t.Error("debe volver")
	}
}

func TestRemoteScreen(t *testing.T) {
	look := remoteLook
	defer func() { remoteLook = look }()
	remoteLook = func(context.Context) core.RemoteAnswer {
		return core.RemoteAnswer{Verdict: core.RemoteNo, Title: "No hay manera"}
	}
	u := newTest(t)
	cmd := openRemote(u)
	u.see(t, core.RemoteLooking, "Cancelar")
	u.Update(cmd())
	u.see(t, "No hay manera", "Probar otra vez", "Volver")
	s := u.top().(*remoteScreen)
	u.Update(remoteLookMsg{core.RemoteAnswer{Title: "Podría servir"}})
	u.see(t, "Podría servir", core.RemoteStart)
	u.Update(remoteReadyMsg{s, nil, errors.New("no se dio permiso")})
	u.see(t, "no se dio permiso", core.RemoteStart)
	u.press("esc")
	if s.ctx.Err() == nil {
		t.Error("al salir debe cancelarse")
	}
}

func TestSwitchLanguage(t *testing.T) {
	defer idioma.SetEnglish(false)
	u := newTest(t)
	testServer(t, u)
	u.see(t, "Crear servidor", "English")
	for !strings.Contains(u.top().(*home).menu.items[u.top().(*home).menu.cursor].key, "language") {
		u.press("down")
	}
	u.press("enter")
	u.see(t, "Create server", "Report a problem", "Español", "move")
}
