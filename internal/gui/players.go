package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
)

type playersTab struct {
	p     *serverPage
	root  fyne.CanvasObject
	list  *fyne.Container
	shown string
	white *toggle
	other *widget.Entry
	btn   *widget.Button
	set   core.Settings
}

func newPlayersTab(p *serverPage) *playersTab {
	t := &playersTab{p: p, list: vbox(6), other: widget.NewEntry()}
	t.other.SetPlaceHolder("Nombre, igual que en el juego")
	t.btn = button("Gestionar", nil, func() { t.manageOther() })
	t.other.OnSubmitted = func(string) { t.manageOther() }
	t.white = newToggle(false, func(on bool) {
		err := p.srv.SetWhitelist(on)
		if err != nil {
			p.u.fail(err)
		}
		p.reload()
	})
	help := "Para añadir a alguien a la whitelist, o desbloquear a quien ya no está dentro. Importan las mayúsculas."
	if p.srv.Snapshot().Pure() {
		help = "Para añadir a alguien a la whitelist. Es su nombre de Xbox, el que sale en el juego."
	}
	t.root = container.NewVScroll(vbox(12,
		section("Jugando ahora", t.list),
		section("Otro jugador", hint(help),
			container.NewBorder(nil, nil, nil, t.btn, t.other)),
		card(setting("Whitelist", "Solo entran los jugadores que tú añadas.", t.white))))
	t.load()
	return t
}

func (t *playersTab) load() {
	if set, err := t.p.srv.Settings(); err == nil {
		t.set = set
		t.white.on = set.Whitelist
		t.white.Refresh()
	}
	t.shown = "-"
	t.refresh(t.p.srv.Snapshot())
}

func (t *playersTab) refresh(v core.Snapshot) {
	online := v.State == core.Running
	key := fmt.Sprint(online, v.Players)
	if key == t.shown {
		return
	}
	t.shown = key
	if online {
		t.btn.Enable()
	} else {
		t.btn.Disable()
	}
	t.list.Objects = nil
	for _, name := range v.Players {
		more := button("", theme.MoreHorizontalIcon(), nil)
		more.OnTapped = func() { t.menu(name, more) }
		row := container.NewBorder(nil, nil, avatar(name, 34),
			container.NewCenter(hbox(6, button("Hacer admin", nil, func() { t.do(core.Op, name) }), button("Expulsar", nil, func() { t.do(core.Kick, name) }), more)),
			pad(centerV(newLine(name, 15, colText, true)), 0, 12))
		t.list.Add(container.NewStack(box(colRaised, 10), pad(row, 8, 10)))
	}
	if len(v.Players) == 0 {
		text := "Todavía no hay nadie jugando."
		if !online {
			text = "Inicia el servidor para gestionar a los jugadores."
		}
		t.list.Add(hint(text))
	}
	t.list.Refresh()
}

func (t *playersTab) manageOther() {
	name := t.other.Text
	if err := t.p.srv.CheckPlayer(name); err != nil {
		t.p.u.fail(err)
		return
	}
	t.menu(name, t.btn)
}

func (t *playersTab) menu(name string, at fyne.CanvasObject) {
	item := func(label string, a core.PlayerAction) *fyne.MenuItem {
		return fyne.NewMenuItem(label, func() { t.do(a, name) })
	}
	m := fyne.NewMenu("",
		item("Hacer admin", core.Op), item("Quitar admin", core.Deop), fyne.NewMenuItemSeparator(),
		item("Añadir a la whitelist", core.WhitelistAdd), item("Quitar de la whitelist", core.WhitelistRemove), fyne.NewMenuItemSeparator(),
		item("Expulsar", core.Kick))
	if !t.p.srv.Snapshot().Pure() { // Bedrock no tiene bloqueos
		m.Items = append(m.Items, item("Bloquear", core.Ban), item("Desbloquear", core.Pardon))
	}
	widget.ShowPopUpMenuAtRelativePosition(m, t.p.u.win.Canvas(), fyne.NewPos(0, at.Size().Height+2), at)
}

func (t *playersTab) do(a core.PlayerAction, name string) {
	switch {
	case a == core.Op && t.set.NonPremium:
		t.p.u.ask("Hacer admin", "En modo no premium, cualquiera que entre con el nombre "+name+" será admin.", "Hacer admin a "+name, false, func() { t.send(a, name) })
	case a == core.Ban:
		t.p.u.ask("Bloquear", name+" no podrá volver a entrar hasta que lo desbloquees.", "Bloquear a "+name, true, func() { t.send(a, name) })
	default:
		t.send(a, name)
	}
}

func (t *playersTab) send(a core.PlayerAction, name string) {
	u, s := t.p.u, t.p.srv
	u.async(func() {
		reply, err := s.Ask(func() error { return s.Player(a, name) })
		switch { // recargar la whitelist no dice a quien se añadio
		case a == core.WhitelistAdd:
			reply = name + " ya puede entrar"
		case a == core.WhitelistRemove:
			reply = name + " ya no está en la whitelist"
		case reply == "":
			reply = "Comando enviado"
		default:
			reply = "El servidor responde: " + reply
		}
		fyne.Do(func() {
			if err != nil {
				u.fail(err)
				return
			}
			u.toast(reply, false)
		})
	})
}
