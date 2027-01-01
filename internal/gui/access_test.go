package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/galleto/CraftEnCasa/internal/core"
)

func TestAccessScreens(t *testing.T) {
	u := newTest(t, 0)
	set := core.DefaultSettings()
	set.Port, set.Remote = 24565, true
	s, err := u.app.Create(core.CreateOptions{Settings: set, Provider: "paper", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	home := core.DefaultSettings()
	home.Name, home.Port = "Un servidor de la casa con nombre largo", 24566
	if _, err := u.app.Create(core.CreateOptions{Settings: home, Provider: "paper", Version: "26.4.1", AcceptEULA: true}); err != nil {
		t.Fatal(err)
	}
	u.open(s)
	see(t, u, core.MarkLocal, core.MarkRemote)
	p := u.pages[s]
	show := func(name string) {
		if dir := os.Getenv("LANMODE_PLACE_SHOTS"); dir != "" {
			t.Setenv("LANMODE_SHOTS", dir)
			u.win.Resize(fyne.NewSize(1080, 740))
			shot(t, u, name)
		}
	}
	v := s.Snapshot()
	v.State, v.Port, v.FarPort = core.Running, 24565, 24600
	p.panel.refresh(v)
	see(t, u, core.ListEmpty)
	v.FarAddress = "2001-db8-12-34-56-78-9a-bc.sslip.io"
	v.Knocks = []core.Knock{{Name: "MitsuhaTi", Far: true, Known: true, At: time.Now()}, {Name: "Leo_77", At: time.Now()}}
	p.panel.refresh(v)
	see(t, u, "2 quieren entrar.", v.FarAddress+":24600", "Copiar invitación", core.FarClose)
	show("java-panel")
	os.WriteFile(filepath.Join(s.Snapshot().Dir, "whitelist.json"), []byte(`[{"uuid":"a","name":"Galleto"},{"uuid":"b","name":"Ana_9"}]`), 0o644)
	p.open(playersIndex)
	v.Players = []string{"Galleto"}
	p.players.refresh(v)
	see(t, u, core.KnockTitle, "MitsuhaTi", core.KnockLet, core.KnockBlock, core.ListTitle, "Ana_9", "Quitar", core.KnockWarn(v.Knocks[0]))
	show("java-jugadores")
	v.Knocks = []core.Knock{{Far: true, At: time.Now()}}
	p.players.refresh(v)
	see(t, u, core.KnockNobody)

	u.announce(s, v)
	n := u.toastID
	if u.announce(s, v); u.toastID != n {
		t.Error("avisa dos veces de lo mismo")
	}
}

func TestSaverScreens(t *testing.T) {
	u := newTest(t, 0)
	set := core.DefaultSettings()
	set.Port, set.Sleep = 24565, 10
	s, err := u.app.Create(core.CreateOptions{Settings: set, Provider: "paper", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	u.open(s)
	p := u.pages[s]
	show := func(name string) {
		if dir := os.Getenv("LANMODE_PLACE_SHOTS"); dir != "" {
			t.Setenv("LANMODE_SHOTS", dir)
			u.win.Resize(fyne.NewSize(1080, 740))
			shot(t, u, name)
		}
	}
	v := s.Snapshot()
	v.State, v.Message = core.Sleeping, core.SleepText
	p.paint(v)
	see(t, u, core.Sleeping.String(), core.SleepText, core.WakeNow, "Detener")
	show("saver-panel")
	p.open(3)
	see(t, u, core.SaverTitle, core.SaverHelp, "Nunca", "10 min")
	p.settings.root.Objects[0].(*fyne.Container).Objects[0].(*container.Scroll).ScrollToOffset(fyne.NewPos(0, 560))
	show("saver-ajustes")
}

func TestSecretLogo(t *testing.T) {
	newTest(t, 0)
	name := newLine("", 12, colGold, false)
	p := secretLogo(52, name)
	seen := map[string]bool{}
	for range len(flavors) - 1 {
		test.Tap(p)
		seen[name.full] = true
		if !name.Visible() {
			t.Error("no dice el sabor")
		}
	}
	if len(seen) != 8 {
		t.Error("deben ser 8 sabores distintos", seen)
	}
	if test.Tap(p); name.Visible() {
		t.Error("la original no lleva nombre")
	}
}

func TestStyleCookies(t *testing.T) {
	seen := map[string]bool{}
	for _, rows := range [][]string{cookie, glaze, gems, tower} {
		for _, r := range rows {
			if len(r) != 16 || len(rows) != 16 {
				t.Fatalf("dibujo torcido: %q", r)
			}
		}
	}
	for _, id := range []string{"normal", "plugins", "mods", "both", "pack"} {
		seen[string(drawStyle(id).Pix)] = true
	}
	if len(seen) != 5 {
		t.Error("cada forma de jugar necesita su galleta")
	}
}
