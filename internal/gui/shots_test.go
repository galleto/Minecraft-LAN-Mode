package gui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/version"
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

// TestReadmeShots hace las capturas del README con un servidor de verdad:
//
//	LANMODE_README=docs/capturas LANMODE_DATA=/tmp/datos go test ./internal/gui -run Readme
func TestReadmeShots(t *testing.T) {
	dir := os.Getenv("LANMODE_README")
	if dir == "" {
		t.Skip("solo a mano")
	}
	t.Setenv("LANMODE_SHOTS", dir)
	version.Version = "v1.1.0"
	localAddresses = func() []string { return []string{"192.168.1.20"} }
	a, _, err := core.Open(os.Getenv("LANMODE_DATA"))
	if err != nil {
		t.Fatal(err)
	}
	fy := test.NewTempApp(t)
	u := newUI(fy, a, testVersions, func(fn func()) { fn() })
	u.win.Resize(fyne.NewSize(1080, 740))
	cover := &ui{win: fy.NewWindow("")}
	cover.win.SetPadded(false)
	cover.win.SetContent(banner())
	cover.win.Resize(fyne.NewSize(1280, 400))
	shot(t, cover, "portada")
	cover.win.Resize(fyne.NewSize(1280, 640)) // vista previa al compartir el enlace
	shot(t, cover, "social")

	s := a.Servers()[0]
	p := u.pages[s]
	u.openCreate()
	u.create.place(true)
	u.create.eula = true
	u.create.build()
	shot(t, u, "crear")
	u.open(s)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(40 * time.Second)
	for i := 0; i < 120 && len(s.Snapshot().Players) < 2; i++ {
		time.Sleep(500 * time.Millisecond)
	}
	if _, err := s.Backup(); err != nil {
		t.Error(err)
	}
	u.refresh()
	p.panel.showWall(firewall.Report{State: firewall.Open})
	p.open(0)
	shot(t, u, "panel")
	p.open(1)
	shot(t, u, "consola")
	p.open(4)
	shot(t, u, "copias")
}

// banner es la portada del README.
func banner() fyne.CanvasObject {
	title := vbox(0, tag("CraftEnCasa", 68, colCream, true),
		tag("Tu servidor en casa, en pocos clics", 28, colCreamD, false))
	return container.NewStack(planks(rgb(0x5A4127)), container.NewCenter(hbox(40,
		container.NewCenter(logo(224)), container.NewCenter(title))))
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

// planks es un fondo de tablones que se redibuja al cambiar de tamaño.
func planks(tone color.NRGBA) fyne.CanvasObject {
	const cell = 4
	img := &canvas.Image{FillMode: canvas.ImageFillStretch, ScaleMode: canvas.ImageScalePixels}
	cols, rows := 0, 0
	return container.New(onResize{func(s fyne.Size) {
		w, h := int(s.Width/cell+.99), int(s.Height/cell+.99)
		if w <= 0 || h <= 0 || w == cols && h == rows {
			return
		}
		cols, rows = w, h
		img.Image = drawPlanks(w, h, tone)
		img.Refresh()
	}}, img)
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

// TestGuideShots hace las capturas del README que no necesitan un servidor encendido, con
// jugadores de ejemplo, y los iconos de sus tablas:
//
//	LANMODE_GUIDE=$PWD/docs go test ./internal/gui -run GuideShots
func TestGuideShots(t *testing.T) {
	dir := os.Getenv("LANMODE_GUIDE")
	if dir == "" {
		t.Skip("solo a mano")
	}
	t.Setenv("LANMODE_SHOTS", filepath.Join(dir, "capturas"))
	old := localAddresses
	localAddresses = func() []string { return []string{"192.168.1.20"} }
	defer func() { localAddresses = old }()

	icons := map[string]image.Image{"local": drawCookie(flavors[0]), "distancia": drawRemote()}
	for _, id := range []string{"normal", "plugins", "mods", "both", "pack"} {
		icons[id] = drawStyle(id)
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
		f, err := os.Create(filepath.Join(dir, "iconos", name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, big); err != nil {
			t.Error(err)
		}
		f.Close()
	}

	u := newTest(t, 0)
	u.win.Resize(fyne.NewSize(1080, 740))
	u.create.place(false)
	shot(t, u, "elegir")
	u.create.place(true)
	u.win.Resize(fyne.NewSize(1080, 900))
	shot(t, u, "crear")
	u.win.Resize(fyne.NewSize(1080, 740))

	create := func(name, kind, ver string, port int, far bool) *core.Server {
		set := core.DefaultSettings()
		set.Name, set.Port, set.Remote = name, port, far
		s, err := u.app.Create(core.CreateOptions{Settings: set, Provider: kind, Version: ver, AcceptEULA: true})
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(s.Snapshot().Dir, "whitelist.json"), []byte(`[{"uuid":"a","name":"Galletita_01"},{"uuid":"b","name":"Nandu_MX"}]`), 0o644)
		return s
	}
	home := create("Servidor de la casa", "paper", "26.4.1", 25565, false)
	far := create("Con mis amigos", "paper", "26.4.1", 25566, true)
	u.refresh()
	show := func(s *core.Server, tab int, name string, change func(*core.Snapshot)) {
		u.open(s)
		u.pages[s].open(tab)
		v := s.Snapshot()
		v.State, v.Port, v.Players = core.Running, 25565, []string{"Galletita_01", "Nandu_MX"}
		change(&v)
		u.pages[s].paint(v)
		u.pages[s].panel.showWall(firewall.Report{State: firewall.Open})
		for _, r := range u.sideRows {
			c, sub, tone := colDim, "Apagado · 26.4.1", colCreamD
			if r.srv == s {
				c, sub = stateColor(v), "En línea · 2 jugando"
				if text := waiting(v); text != "" {
					sub, tone = text, colGold
				}
			}
			r.dot.FillColor = c
			r.dot.Refresh()
			r.sub.set(sub, tone)
		}
		shot(t, u, name)
	}
	show(home, 0, "panel", func(*core.Snapshot) {})
	show(home, playersIndex, "jugadores", func(v *core.Snapshot) {
		v.Knocks = []core.Knock{{Name: "Leo_77", At: time.Date(2026, 1, 1, 18, 30, 0, 0, time.Local)}}
	})
	show(far, 0, "distancia", func(v *core.Snapshot) {
		v.FarAddress, v.FarPort = "2001-db8-12-34-56-78-9a-bc.sslip.io", 24600
	})
}
