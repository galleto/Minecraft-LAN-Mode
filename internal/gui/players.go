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
	p       *serverPage
	root    *container.Scroll
	body    *fyne.Container
	doors   *fyne.Container // quien intento entrar
	list    *fyne.Container // jugando ahora
	allowed *fyne.Container
	blocked *fyne.Container
	shown   string
	white   *toggle
	other   *widget.Entry
	add     *widget.Button
	more    *widget.Button
	set     core.Settings
}

func newPlayersTab(p *serverPage) *playersTab {
	t := &playersTab{p: p, list: vbox(6), allowed: vbox(6), doors: container.NewStack(), blocked: container.NewStack(), other: widget.NewEntry()}
	t.other.SetPlaceHolder("Nombre, igual que en el juego")
	t.add = primary("Agregar", theme.ContentAddIcon(), t.addOther)
	t.more = button("", theme.MoreHorizontalIcon(), t.manageOther)
	t.other.OnSubmitted = func(string) { t.addOther() }
	t.white = newToggle(false, func(on bool) {
		if err := p.srv.SetWhitelist(on); err != nil {
			p.u.fail(err)
		}
		p.reload()
	})
	help := "Agrega a un amigo con el nombre que usa en Minecraft. Importan las mayúsculas."
	if p.srv.Snapshot().Pure() {
		help = "Agrega a un amigo con su nombre de Xbox, igual que sale en su perfil: importan los espacios y los números del final."
	}
	head := container.NewBorder(nil, nil, nil, container.NewCenter(t.white),
		centerV(vbox(1, newLine(core.ListTitle, 16, colText, true), newLine("Whitelist: solo entran los que estén aquí", 12, colDim, false))))
	t.body = vbox(12, t.doors,
		section("Jugando ahora", t.list),
		card(vbox(12, head, t.allowed, hint(help), container.NewBorder(nil, nil, nil, hbox(6, t.add, t.more), t.other))),
		t.blocked)
	t.root = container.NewVScroll(t.body)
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

func playerRow(name, sub string, buttons ...fyne.CanvasObject) fyne.CanvasObject {
	text := vbox(1, newLine(name, 15, colText, true))
	if sub != "" {
		text.Add(newLine(sub, 12, colDim, false))
	}
	row := container.NewBorder(nil, nil, container.NewCenter(avatar(name, 34)), container.NewCenter(hbox(6, buttons...)), pad(centerV(text), 0, 12))
	return container.NewStack(box(colRaised, 10), pad(row, 8, 10))
}

func (t *playersTab) refresh(v core.Snapshot) {
	online := v.State == core.Running
	names, err := t.p.srv.Allowed()
	blocked := t.p.srv.Blocked()
	key := fmt.Sprint(online, v.Players, v.Knocks, names, blocked, err, t.set.Whitelist, v.FarAddress, v.FarPersonal)
	if key == t.shown {
		return
	}
	t.shown = key
	act := func(b *widget.Button) *widget.Button {
		if !online {
			b.Disable()
		}
		return b
	}
	for _, b := range []*widget.Button{t.add, t.more} {
		if b.Enable(); !online {
			b.Disable()
		}
	}

	t.doors.Objects = nil
	if len(v.Knocks) > 0 {
		rows := vbox(8, newLine(core.KnockTitle, 16, colGold, true))
		for _, k := range v.Knocks {
			drop := button("", theme.CancelIcon(), func() { t.p.srv.Forget(k.Name) })
			if k.Name == "" {
				rows.Add(container.NewBorder(nil, nil, nil, drop, flush(para(core.KnockNobody))))
				continue
			}
			rows.Add(playerRow(k.Name, core.KnockText(k),
				primary(core.KnockLet, theme.ConfirmIcon(), func() { t.do(core.WhitelistAdd, k.Name) }),
				button(core.KnockBlock, nil, func() { t.do(core.Ban, k.Name) }), drop))
		}
		rows.Add(hint(core.KnockHelp))
		frame := box(mix(colCard, colGold, .10), 12)
		frame.StrokeColor, frame.StrokeWidth = alpha(colGold, 150), 1.5
		t.doors.Add(container.NewStack(frame, pad(rows, 16, 18)))
	}
	visible(t.doors, len(v.Knocks) > 0)

	t.list.Objects = nil
	for _, name := range v.Players {
		more := button("", theme.MoreHorizontalIcon(), nil)
		more.OnTapped = func() { t.menu(name, more) }
		t.list.Add(playerRow(name, "", button("Hacer admin", nil, func() { t.do(core.Op, name) }), button("Expulsar", nil, func() { t.do(core.Kick, name) }), more))
	}
	if len(v.Players) == 0 {
		text := "Todavía no hay nadie jugando."
		if !online {
			text = "Inicia el servidor para gestionar a los jugadores."
		}
		t.list.Add(hint(text))
	}

	t.allowed.Objects = nil
	switch {
	case err != nil:
		t.allowed.Add(notice(capital(err.Error()), colRed))
	case !t.set.Whitelist:
		t.allowed.Add(notice(core.ListOff, colGold))
	case len(names) == 0:
		t.allowed.Add(notice(core.ListEmpty, colGold))
	}
	for _, a := range names {
		sub := ""
		if a.NotYet {
			sub = core.ListNotYet
		}
		var buttons []fyne.CanvasObject
		if v.FarPersonal && v.FarAddress != "" {
			buttons = append(buttons, button("Copiar su invitación", theme.ContentCopyIcon(), func() { t.invite(a.Name) }))
		}
		buttons = append(buttons, act(button("Quitar", nil, func() { t.do(core.WhitelistRemove, a.Name) })))
		t.allowed.Add(playerRow(a.Name, sub, buttons...))
	}

	t.blocked.Objects = nil
	if len(blocked) > 0 {
		rows := vbox(6)
		for _, name := range blocked {
			rows.Add(playerRow(name, "No entra ni te avisa si lo intenta", act(button("Desbloquear", nil, func() { t.do(core.Pardon, name) }))))
		}
		t.blocked.Add(section("Bloqueados", rows))
	}
	visible(t.blocked, len(blocked) > 0)
	t.root.Refresh()
}

func (t *playersTab) invite(name string) {
	text, err := t.p.srv.FriendInvite(name)
	if err != nil {
		t.p.u.fail(err)
		return
	}
	t.p.u.fy.Clipboard().SetContent(text)
	t.p.u.toast("Invitación de "+name+" copiada. Mándasela solo a esa persona.", false)
}

func (t *playersTab) addOther() {
	if err := t.p.srv.CheckPlayer(t.other.Text); err != nil {
		t.p.u.fail(err)
		return
	}
	t.do(core.WhitelistAdd, t.other.Text)
	t.other.SetText("")
}

func (t *playersTab) manageOther() {
	name := t.other.Text
	if err := t.p.srv.CheckPlayer(name); err != nil {
		t.p.u.fail(err)
		return
	}
	t.menu(name, t.more)
}

func (t *playersTab) menu(name string, at fyne.CanvasObject) {
	item := func(label string, a core.PlayerAction) *fyne.MenuItem {
		return fyne.NewMenuItem(label, func() { t.do(a, name) })
	}
	m := fyne.NewMenu("",
		item("Hacer admin", core.Op), item("Quitar admin", core.Deop), fyne.NewMenuItemSeparator(),
		item("Agregar a tu lista", core.WhitelistAdd), item("Quitar de tu lista", core.WhitelistRemove), fyne.NewMenuItemSeparator(),
		item("Expulsar", core.Kick), item("Bloquear", core.Ban), item("Desbloquear", core.Pardon))
	widget.ShowPopUpMenuAtRelativePosition(m, t.p.u.win.Canvas(), fyne.NewPos(0, at.Size().Height+2), at)
}

func (t *playersTab) do(a core.PlayerAction, name string) {
	switch {
	case a == core.Op && t.set.NonPremium:
		t.p.u.ask("Hacer admin", "En modo no premium, cualquiera que entre con el nombre "+name+" será admin.", "Hacer admin a "+name, false, func() { t.send(a, name) })
	case a == core.Ban:
		t.p.u.ask("Bloquear", name+" no podrá entrar, y no te avisaré si lo intenta. Puedes desbloquearlo cuando quieras.", "Bloquear a "+name, true, func() { t.send(a, name) })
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
			reply = name + " ya está en tu lista. Dile que entre."
			if s.Snapshot().FarPersonal {
				reply = name + " ya está en tu lista. Si juega desde otra casa, copia su invitación y mándasela."
			}
		case a == core.WhitelistRemove:
			reply = name + " ya no está en tu lista"
		case a == core.Ban:
			reply = name + " está bloqueado"
		case a == core.Pardon:
			reply = name + " ya no está bloqueado"
		case reply == "":
			reply = "Comando enviado"
		default:
			reply = "El servidor responde: " + reply
		}
		fyne.Do(func() {
			t.refresh(s.Snapshot())
			if err != nil {
				u.fail(err)
				return
			}
			u.toast(reply, false)
		})
	})
}
