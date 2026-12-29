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

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/firewall"
	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
	"github.com/galleto/Minecraft-LAN-Mode/internal/version"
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
	version.Version = "v1.0.0"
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
	title := vbox(0, tag("Minecraft LAN Mode", 68, colCream, true),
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
