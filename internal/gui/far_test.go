package gui

import (
	"os"
	"testing"
	"time"

	"fyne.io/fyne/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

func TestFarCard(t *testing.T) {
	if why := provider.BedrockSystem(); why != "" {
		t.Skip(why)
	}
	old := localAddresses
	localAddresses = func() []string { return []string{"192.168.1.20"} }
	defer func() { localAddresses = old }()
	u := newTest(t, 0)
	set := core.DefaultSettings()
	set.Port, set.Remote = 24565, true
	s, err := u.app.Create(core.CreateOptions{Settings: set, Provider: "bedrock", Version: "1.26.71.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	u.open(s)
	see(t, u, core.FarTitle, core.FarMine, core.FarNotIt)
	if pan := u.pages[s].panel; pan.address.Visible() || !pan.home.Visible() {
		t.Error("a distancia, la dirección de la casa va en chico")
	}
	if dir := os.Getenv("LANMODE_PLACE_SHOTS"); dir != "" {
		t.Setenv("LANMODE_SHOTS", dir)
		u.win.Resize(fyne.NewSize(1080, 740))
		shot(t, u, "lejos-0")
	}
	p := u.pages[s].panel
	v := s.Snapshot()
	show := func(name string) {
		p.refresh(v)
		if dir := os.Getenv("LANMODE_PLACE_SHOTS"); dir != "" {
			t.Setenv("LANMODE_SHOTS", dir)
			u.win.Resize(fyne.NewSize(1080, 740))
			shot(t, u, name)
		}
	}
	v.State, v.Port, v.FarPort = core.Running, 24565, 24600
	show("lejos-1")
	see(t, u, core.FarHelp, core.FarOpen, core.FarList)
	v.FarBusy = true
	show("lejos-2")
	see(t, u, core.FarBusy, "Cancelar")
	v.FarBusy, v.FarAddress = false, "2001-db8-12-34-56-78-9a-bc.sslip.io"
	show("lejos-3")
	see(t, u, v.FarAddress, "Puerto: 24600", "Copiar invitación", core.FarClose, core.FarSecret)
	v.FarUntil = time.Now().Add(10 * time.Minute)
	show("lejos-4")
	see(t, u, "Se cierra sola a las", core.FarStay)
	v.Name, v.FarSoon = "Casa", true
	show("lejos-5")
	see(t, u, core.FarMore, "La entrada de Casa se cierra")
	v.FarSoon, v.FarStay, v.Fell = false, true, time.Now()
	show("lejos-6")
	see(t, u, core.FarStays, core.FarLimit, "El servidor se cayó a las")

	u.announce(s, v)
	v.FarAddress = "2001-db8--7.sslip.io"
	u.announce(s, v)
	see(t, u, "Cambió la dirección de Casa")
}
