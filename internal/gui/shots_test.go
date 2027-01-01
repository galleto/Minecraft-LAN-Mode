package gui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

func shot(t *testing.T, u *ui, name string) {
	t.Helper()
	f, err := os.Create(filepath.Join(os.Getenv("LANMODE_SHOTS"), name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, u.win.Canvas().Capture()); err != nil {
		t.Fatal(err)
	}
}

// TestShots guarda capturas de cada pantalla para revisarlas a ojo:
//
//	LANMODE_SHOTS=/tmp/x LANMODE_DATA=/tmp/datos go test ./internal/gui -run Shots
func TestShots(t *testing.T) {
	if os.Getenv("LANMODE_SHOTS") == "" {
		t.Skip("solo a mano")
	}
	a, _, err := core.Open(os.Getenv("LANMODE_DATA"))
	if err != nil {
		t.Fatal(err)
	}
	fy := test.NewTempApp(t)
	u := newUI(fy, a, testVersions, func(fn func()) { fn() })
	if w := os.Getenv("LANMODE_WORLD"); w != "" {
		u.win.Resize(fyne.NewSize(1080, 860))
		u.openCreate()
		u.create.place(true)
		u.create.load(w)
		u.create.version = "1.20.6"
		u.create.changed()
		shot(t, u, "importado")
		u.create.reset()
		u.create.more = true
		u.create.build()
		u.create.scroll.Offset.Y = 260
		u.create.scroll.Refresh()
		shot(t, u, "mas-ajustes")
		return
	}
	size := func(w, h float32) { u.win.Resize(fyne.NewSize(w, h)) }
	size(1080, 740)
	s := a.Servers()[0]
	p := u.pages[s]
	shot(t, u, "panel-off")
	p.open(3)
	shot(t, u, "ajustes")
	p.backups.create()
	p.open(4)
	shot(t, u, "copias")
	p.changeType()
	shot(t, u, "tipo")
	u.modals[0].close()
	paper, _ := provider.Get("paper")
	p.confirmChange(paper, "26.4.1")
	shot(t, u, "cambiar-tipo")
	u.modals[0].close()
	p.changeVersion()
	shot(t, u, "version")
	u.modals[0].close()
	p.delete()
	shot(t, u, "eliminar")
	u.modals[0].close()
	u.openCreate()
	u.create.place(true)
	u.create.changed()
	shot(t, u, "crear")
	u.pickWorld(func(string) {})
	shot(t, u, "importar")
	u.modals[0].close()
	u.open(s)
	p.open(0)
	u.start(s)
	time.Sleep(1500 * time.Millisecond)
	u.refresh()
	shot(t, u, "panel-start")
	for i := 0; i < 60 && s.Snapshot().State != core.Running; i++ {
		time.Sleep(500 * time.Millisecond)
	}
	if os.Getenv("LANMODE_WAIT") != "" {
		time.Sleep(8 * time.Second) // para que entre el jugador de prueba
	}
	u.refresh()
	u.toast("Dirección copiada: 192.168.1.20:25565. Pégasela a tus amigos.", false)
	shot(t, u, "panel-on")
	p.open(1)
	shot(t, u, "consola")
	p.open(2)
	shot(t, u, "jugadores")
	p.panel.showWall(firewall.Report{State: firewall.Blocked, Name: "ufw"})
	p.open(0)
	shot(t, u, "firewall")
	size(860, 600)
	p.open(0)
	shot(t, u, "pequena")
	if err := a.Shutdown(40 * time.Second); err != nil {
		t.Error(err)
	}
}

// TestIcon escribe el icono que lleva el .exe de Windows, para que sea el mismo que
// dibuja la app: LANMODE_ICON=ruta/icono.png
func TestIcon(t *testing.T) {
	path := os.Getenv("LANMODE_ICON")
	if path == "" {
		t.Skip("solo a mano")
	}
	if err := os.WriteFile(path, appIcon.Content(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// english hace las del README en ingles: LANMODE_EN=1 y docs/en en vez de docs.
var english = os.Getenv("LANMODE_EN") != ""

func say(es, en string) string {
	if english {
		return en
	}
	return es
}

// banner es la portada del README: tablones, la galleta y los sistemas donde funciona.
func banner(w, h float32) fyne.CanvasObject {
	const cell = 4
	wood := drawPlanks(int(w)/cell, int(h)/cell, rgb(0x5A4127))
	back := &canvas.Image{Image: wood, FillMode: canvas.ImageFillStretch, ScaleMode: canvas.ImageScalePixels}
	title := vbox(0, tag("CraftEnCasa", 68, colCream, true),
		tag(say("Tu servidor en casa, en pocos clics", "Your server at home, in a few clicks"), 28, colCreamD, false))
	out := container.NewWithoutLayout()
	for i, rows := range [][]string{windowsArt, appleArt, tuxArt} {
		o := pixels(drawRows(rows), 64)
		o.Move(fyne.NewPos(w-292+float32(i)*88, h-96))
		o.Resize(fyne.NewSize(64, 64))
		out.Add(o)
	}
	return container.NewStack(back, container.NewCenter(hbox(40,
		container.NewCenter(logo(224)), container.NewCenter(title))), out)
}

// Los tres sistemas, dibujados a mano en 16x16.
var (
	windowsArt = []string{
		"................",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		"................",
		"................",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		".bbbbbb..bbbbbb.",
		"................",
	}
	appleArt = []string{
		".........ww.....",
		"........www.....",
		"........ww......",
		"................",
		"...wwww..wwww...",
		"..wwwwwwwwwwww..",
		".wwwwwwwwwwww...",
		".wwwwwwwwwww....",
		".wwwwwwwwwww....",
		".wwwwwwwwwww....",
		".wwwwwwwwwwww...",
		".wwwwwwwwwwwww..",
		"..wwwwwwwwwwww..",
		"..wwwwwwwwwwww..",
		"...wwwwwwwwww...",
		"....www..www....",
	}
	tuxArt = []string{
		"......kkkk......",
		".....kkkkkk.....",
		".....kkkkkk.....",
		".....wwkkww.....",
		".....wkkkkw.....",
		".....kyyyyk.....",
		".....kkyykk.....",
		"....kkwwwwkk....",
		"...kkwwwwwwkk...",
		"...kwwwwwwwwk...",
		"..kkwwwwwwwwkk..",
		"..kkwwwwwwwwkk..",
		"..kkwwwwwwwwkk..",
		"..yyywwwwwwyyy..",
		".yyyyywwwwyyyyy.",
		"..yyyy.kk.yyyy..",
	}
)

func drawRows(rows []string) *image.NRGBA {
	tones := map[rune]color.NRGBA{'b': rgb(0x3FA9F5), 'w': rgb(0xF4F1E8), 'k': rgb(0x15130F), 'y': rgb(0xF5B82E)}
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		for x, r := range row {
			if c, ok := tones[r]; ok {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

// TestCover hace la portada del README y la imagen que sale al compartir el enlace.
//
//	LANMODE_COVER=$PWD/docs/capturas go test ./internal/gui -run Cover
func TestCover(t *testing.T) {
	dir := os.Getenv("LANMODE_COVER")
	if dir == "" {
		t.Skip("solo a mano")
	}
	a := test.NewTempApp(t)
	a.Settings().SetTheme(lanTheme{})
	w := a.NewWindow("")
	w.SetPadded(false)
	for name, h := range map[string]float32{"portada": 400, "social": 640} {
		w.SetContent(banner(1280, h))
		w.Resize(fyne.NewSize(1280, h))
		savePNG(t, filepath.Join(dir, name+".png"), w.Canvas().Capture())
	}
}

// drawPlanks dibuja tablones de madera, en pixeles.
func drawPlanks(w, h int, tone color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	black, white := rgb(0), rgb(0xFFE2B0)
	for y := range h {
		plank := y / 10
		for x := range w {
			joint := (x + plank*23) % 46
			c := mix(tone, black, .10*noise(uint32(plank), (x+plank*23)/46, 3))
			// La veta son rayas largas: el ruido cambia poco a lo ancho.
			if n := noise(11, x/7+plank*5, y); n > .74 {
				c = mix(c, black, .12)
			} else if n < .16 {
				c = mix(c, white, .06)
			}
			switch {
			case y%10 == 9 || joint == 0:
				c = mix(tone, black, .42)
			case y%10 == 0:
				c = mix(c, white, .08)
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// turf dibuja tierra con pasto arriba, en pixeles de 4.
func turf(img *image.NRGBA, skip image.Rectangle) {
	const zoom = 4
	p, b := palettes[day], img.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			if (image.Point{X: x, Y: y}).In(skip) {
				continue
			}
			cx, cy := x/zoom, y/zoom
			c, r := p.dirt, noise(5, cx, cy)
			switch hang := 3 + int(noise(9, cx, 0)*3); {
			case cy < hang && r > .6:
				c = p.grassD
			case cy < hang:
				c = p.grass
			case r > .86:
				c = mix(p.dirt, rgb(0xFFFFFF), .14)
			case r > .6:
				c = p.dirtD
			}
			img.SetNRGBA(x, y, c)
		}
	}
}

// framed pone la captura dentro de un marco de bloque de pasto.
func framed(shot image.Image) image.Image {
	const side, top, edge = 28, 40, 4
	b := shot.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx()+2*side, b.Dy()+top+side))
	in := image.Rect(side, top, side+b.Dx(), top+b.Dy())
	turf(img, in)
	draw.Draw(img, in.Inset(-edge), image.NewUniform(rgb(0x2A1D14)), image.Point{}, draw.Src)
	draw.Draw(img, in, shot, b.Min, draw.Src)
	return img
}

// TestAddonShots enseña la pestaña de plugins con resultados reales de Modrinth:
//
//	LANMODE_ADDON_SHOTS=/tmp/x go test ./internal/gui -run AddonShots
func TestAddonShots(t *testing.T) {
	dir := os.Getenv("LANMODE_ADDON_SHOTS")
	if dir == "" {
		t.Skip("solo a mano")
	}
	t.Setenv("LANMODE_SHOTS", dir)
	searchAddons, searchPacks, resolvePack = provider.SearchAddons, provider.SearchPacks, provider.ResolvePack
	u := newTest(t, 0)
	u.win.Resize(fyne.NewSize(1080, 1500))
	c := u.create
	shot(t, u, "crear-normal")
	neo, _ := provider.Get("neoforge")
	u.versions["neoforge"] = []provider.Version{{ID: "26.3"}, {ID: "1.21.1"}}
	c.setType(neo)
	c.version = "1.21.1"
	kind := provider.AddonsFor("neoforge")[0]
	c.shop(kind)
	shot(t, u, "crear-catalogo")
	u.modals[0].close()
	c.picks = []core.Wanted{{ID: "MdwFAVRL", Title: "Cobblemon", Dir: "mods"}}
	c.set.Name, c.set.MOTD = "Casa de Galleto", "§6§lPokémon en casa\n§bEntra con tus §eroomies§b, siempre prendido"
	icon := filepath.Join(t.TempDir(), "icono.png")
	os.WriteFile(icon, appIcon.Content(), 0o644)
	c.icon, _ = core.ReadIcon(icon)
	c.build()
	shot(t, u, "crear-mods")
	u.win.Resize(fyne.NewSize(1080, 1120))
	shot(t, u, "crear")
	u.win.Resize(fyne.NewSize(860, 600))
	c.scroll.ScrollToBottom()
	shot(t, u, "crear-pequena")
	u.win.Resize(fyne.NewSize(1080, 1500))
	c.pickPack()
	shot(t, u, "modpacks")
	u.modals[0].close()
	c.pack = nil
	c.setEdition(true, true)
	fabric, _ := provider.Get("fabric")
	c.setType(fabric)
	shot(t, u, "crear-bedrock-mods")
	c.setEdition(false, false)
	f, err := u.app.Create(core.CreateOptions{Settings: c.set, Provider: "neoforge", Version: "1.21.1", AcceptEULA: true, Icon: c.icon})
	if err != nil {
		t.Fatal(err)
	}
	mods := filepath.Join(f.Snapshot().Dir, "mods")
	os.MkdirAll(mods, 0o755)
	os.MkdirAll(filepath.Join(f.Snapshot().Dir, "libraries/net/neoforged/neoforge/21.1.200"), 0o755)
	for _, x := range []string{"Cobblemon", "Simple Voice Chat", "JEI"} {
		os.WriteFile(filepath.Join(mods, x+".jar"), nil, 0o644)
	}
	u.win.Resize(fyne.NewSize(1080, 740))
	u.open(f)
	shot(t, u, "panel-mods")
	u.pages[f].open(addonsIndex)
	shot(t, u, "amigos")
	u.pages[f].exportMods()
	shot(t, u, "amigos-archivo")
	u.modals[0].close()
	u.win.Resize(fyne.NewSize(1080, 740))
	s, err := u.app.Create(core.CreateOptions{Settings: c.set, Provider: "paper", Version: "26.3", AcceptEULA: true, Icon: c.icon})
	if err != nil {
		t.Fatal(err)
	}
	u.open(s)
	p := u.pages[s]
	p.open(3)
	shot(t, u, "aspecto")
	p.open(addonsIndex)
	shot(t, u, "complementos")
	u.report(s)
	shot(t, u, "reporte")
	u.modals[0].close()
	p.changeType()
	shot(t, u, "tipos")
	u.modals[0].close()
	u.win.Resize(fyne.NewSize(860, 600))
	shot(t, u, "complementos-pequena")
}

// TestGuideShots hace las imagenes del README menos la portada, la consola, las copias y la terminal, con servidores y
// jugadores de ejemplo. LANMODE_DATA es una carpeta de pruebas vacia.
//
//	LANMODE_GUIDE=$PWD/docs LANMODE_DATA=/tmp/datos go test ./internal/gui -run GuideShots
func TestGuideShots(t *testing.T) {
	dir := os.Getenv("LANMODE_GUIDE")
	if dir == "" {
		t.Skip("solo a mano")
	}
	localAddresses = func() []string { return []string{"192.168.1.20"} }
	searchAddons = provider.SearchAddons
	save := func(name string, img image.Image) { t.Helper(); savePNG(t, filepath.Join(dir, name+".png"), img) }

	icons := map[string]image.Image{"local": drawCookie(flavors[0]), "distancia": drawRemote()}
	for _, id := range []string{"normal", "plugins", "mods", "both", "pack"} {
		icons[id] = drawStyle(id)
	}
	if english {
		icons = nil // son los mismos
	}
	os.MkdirAll(filepath.Join(dir, "iconos"), 0o755)
	for name, img := range icons {
		const zoom = 6 // GitHub difumina los dibujos pequeños al ampliarlos
		b := img.Bounds()
		big := image.NewNRGBA(image.Rect(0, 0, b.Dx()*zoom, b.Dy()*zoom))
		for y := range b.Dy() * zoom {
			for x := range b.Dx() * zoom {
				big.Set(x, y, img.At(x/zoom, y/zoom))
			}
		}
		save("iconos/"+name, big)
	}

	a, _, err := core.Open(os.Getenv("LANMODE_DATA"))
	if err != nil {
		t.Fatal(err)
	}
	if english && !idioma.English() {
		a.SwitchLanguage()
	}
	t.Cleanup(func() { idioma.SetEnglish(false) })
	fy := test.NewTempApp(t)
	u := newUI(fy, a, testVersions, func(fn func()) { fn() })
	photo := func(name string) { save("capturas/"+name, framed(u.win.Canvas().Capture())) }
	size := func(h float32) { u.win.Resize(fyne.NewSize(1080, h)) }
	size(740)
	u.create.place(false)
	photo("elegir")
	u.create.place(true)
	size(900)
	photo("crear")
	size(740)

	icon := filepath.Join(t.TempDir(), "icono.png")
	os.WriteFile(icon, appIcon.Content(), 0o644)
	face, err := core.ReadIcon(icon)
	if err != nil {
		t.Fatal(err)
	}
	create := func(name, kind, ver string, port int, far bool) *core.Server {
		set := core.DefaultSettings()
		set.Name, set.Port, set.Remote, set.RAMMB = name, port, far, 2048
		set.MOTD = say("§6§lNoche de construcción\n§bEntra con tus §eamigos§b, siempre prendido", "§6§lBuilding night\n§bJoin with your §efriends§b, always on")
		s, err := a.Create(core.CreateOptions{Settings: set, Provider: kind, Version: ver, AcceptEULA: true, Icon: face})
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(s.Snapshot().Dir, "whitelist.json"), []byte(`[{"uuid":"a","name":"Galletita_01"},{"uuid":"b","name":"Nandu_MX"}]`), 0o644)
		return s
	}
	home := create(say("Servidor de la casa", "Home server"), "paper", "26.4.1", 25565, false)
	far := create(say("Con mis amigos", "With my friends"), "paper", "26.4.1", 25566, true)
	mods := create(say("Mundo con mods", "Modded world"), "neoforge", "1.21.1", 25567, false)
	jars := func(s *core.Server, folder string, names ...string) {
		at := filepath.Join(s.Snapshot().Dir, folder)
		os.MkdirAll(at, 0o755)
		for _, x := range names {
			os.WriteFile(filepath.Join(at, x+".jar"), nil, 0o644)
		}
	}
	jars(home, "plugins", "Chunky", "LuckPerms")
	jars(mods, "mods", "Cobblemon", "JEI", "Simple Voice Chat")
	os.MkdirAll(filepath.Join(mods.Snapshot().Dir, "libraries/net/neoforged/neoforge/21.1.200"), 0o755)
	u.refresh()

	off := func(s *core.Server, tab int, name string) {
		u.open(s)
		u.pages[s].open(tab)
		photo(name)
	}
	off(home, addonsIndex, "plugins")
	off(home, 3, "aspecto")
	off(mods, addonsIndex, "mods")
	on := func(s *core.Server, tab int, name string, change func(*core.Snapshot)) {
		u.open(s)
		u.pages[s].open(tab)
		v := s.Snapshot()
		v.State, v.Port, v.Players = core.Running, 25565, []string{"Galletita_01", "Nandu_MX"}
		change(&v)
		u.pages[s].paint(v)
		u.pages[s].panel.showWall(firewall.Report{State: firewall.Open})
		for _, r := range u.sideRows {
			c, sub, tone := colDim, core.Stopped.String()+" · "+r.srv.Snapshot().Version, colCreamD
			if r.srv == s {
				c, sub = stateColor(v), fmt.Sprintf(idioma.T("%s · %d jugando"), core.Running, 2)
				if text := waiting(v); text != "" {
					sub, tone = text, colGold
				}
			}
			r.dot.FillColor = c
			r.dot.Refresh()
			r.sub.set(sub, tone)
		}
		photo(name)
	}
	on(home, 0, "panel", func(*core.Snapshot) {})
	on(home, playersIndex, "jugadores", func(v *core.Snapshot) {
		v.Knocks = []core.Knock{{Name: "Leo_77", At: time.Date(2026, 1, 1, 18, 30, 0, 0, time.Local)}}
	})
	on(far, 0, "distancia", func(v *core.Snapshot) {
		v.FarAddress, v.FarPort = "2001-db8-12-34-56-78-9a-bc.sslip.io", 24600
	})

}

// TestGuideLive hace las de la consola y las copias, con un servidor de los que dejo TestGuideShots
// encendido de verdad. Hay que repetirla si tarda mas de un minuto en iniciar, como la primera vez:
// Fyne olvida lo que lleva ese tiempo sin pintarse y la captura sale vacia.
//
//	LANMODE_LIVE=$PWD/docs LANMODE_DATA=/tmp/datos go test ./internal/gui -run GuideLive
func TestGuideLive(t *testing.T) {
	dir := os.Getenv("LANMODE_LIVE")
	if dir == "" {
		t.Skip("solo a mano")
	}
	a, _, err := core.Open(os.Getenv("LANMODE_DATA"))
	if err != nil {
		t.Fatal(err)
	}
	if english && !idioma.English() {
		a.SwitchLanguage()
	}
	t.Cleanup(func() { idioma.SetEnglish(false) })
	u := newUI(test.NewTempApp(t), a, testVersions, func(fn func()) { fn() })
	u.win.Resize(fyne.NewSize(1080, 740))
	all := a.Servers()
	home := all[slices.IndexFunc(all, func(s *core.Server) bool { return s.Snapshot().Name == say("Servidor de la casa", "Home server") })]
	u.open(home)
	// Sin los .jar vacios, que Paper no podria abrir.
	os.RemoveAll(filepath.Join(home.Snapshot().Dir, "plugins"))
	u.open(home)
	if err := home.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(30 * time.Second)
	for i := 0; home.Snapshot().State != core.Running; i++ {
		if v := home.Snapshot(); v.State == core.Stopped || i > 180 {
			t.Fatal("no inició: ", v.Err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	for range 2 {
		if _, err := home.Backup(); err != nil {
			t.Error(err)
		}
		time.Sleep(1100 * time.Millisecond) // que no lleven la misma hora
	}
	for _, c := range []string{"time set day", "weather clear", "whitelist add Galletita_01", "whitelist add Nandu_MX", say("say ¡Hoy toca construir la casa!", "say Today we build the house!")} {
		home.Command(c)
		time.Sleep(200 * time.Millisecond)
	}
	u.refresh()
	for name, tab := range map[string]int{"consola": 1, "copias": 4} {
		u.pages[home].open(tab)
		savePNG(t, filepath.Join(dir, "capturas", name+".png"), framed(u.win.Canvas().Capture()))
	}
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// shotIf guarda la captura solo si se piden.
func shotIf(t *testing.T, u *ui, name string) {
	if os.Getenv("LANMODE_SHOTS") != "" {
		shot(t, u, name)
	}
}
