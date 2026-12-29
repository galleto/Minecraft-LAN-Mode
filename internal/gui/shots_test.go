package gui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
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
	size(860, 600)
	p.open(0)
	shot(t, u, "pequena")
	if err := a.Shutdown(40 * time.Second); err != nil {
		t.Error(err)
	}
}
