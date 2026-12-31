package cli

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

func wrap(s string, w int) string { return lipgloss.Wrap(s, w, "") }
func height(s string) int         { return lipgloss.Height(s) }

type serverScreen struct {
	u       *ui
	srv     *core.Server
	menu    menu
	ips     []string // se consultan al entrar y cuando cambia el estado
	state   core.State
	checked bool
	wall    firewall.Report // solo con el servidor en linea
}

type wallMsg struct {
	srv *core.Server
	r   firewall.Report
}

func (s *serverScreen) checkWall() tea.Cmd {
	return func() tea.Msg { return wallMsg{s.srv, s.srv.CheckFirewall()} }
}

func newServerScreen(u *ui, srv *core.Server) *serverScreen {
	return &serverScreen{u: u, srv: srv, ips: lan.Addresses(), state: srv.Snapshot().State}
}

func (s *serverScreen) title() string { return s.srv.Snapshot().Name }
func (s *serverScreen) help() []hint  { return menuHelp }

func (s *serverScreen) address(port int) string {
	if len(s.ips) == 0 {
		return ""
	}
	if s.srv.Snapshot().Pure() {
		return core.BedrockAddress(s.ips[0], port)
	}
	return fmt.Sprintf("%s:%d", s.ips[0], port)
}

func (s *serverScreen) rows() []item {
	v := s.srv.Snapshot()
	var items []item
	switch v.State {
	case core.Stopped:
		items = append(items, item{key: "power", icon: s.u.th.Accent.Render("●"), label: "Iniciar", enter: s.start})
	case core.Working:
		items = append(items, item{key: "power", icon: s.u.th.Red.Render("✗"), label: "Cancelar", enter: s.stop})
	case core.Starting, core.Running:
		items = append(items, item{key: "power", icon: s.u.th.Red.Render("○"), label: "Detener", enter: s.stop})
	}
	items = append(items, item{key: "console", label: "Consola", value: "mensajes y comandos",
		enter: func() tea.Cmd { s.u.push(newConsole(s.u, s.srv)); return nil }})
	if v.State == core.Running {
		about := "tu lista, admin, expulsar"
		if n := len(v.Knocks); n > 0 {
			about = s.u.th.Gold.Render(fmt.Sprintf("▲ %d quieren entrar", n))
			if n == 1 {
				about = s.u.th.Gold.Render("▲ alguien quiere entrar")
			}
		}
		items = append(items, item{key: "players", label: "Jugadores", value: about,
			enter: func() tea.Cmd { s.u.push(newPlayers(s.u, s.srv)); return nil }})
		if a := s.address(v.Port); a != "" {
			items = append(items, item{key: "copy", label: "Copiar dirección", value: a, enter: func() tea.Cmd {
				return tea.Batch(tea.SetClipboard(a), s.u.notify("Dirección enviada al portapapeles: "+a, false))
			}})
		}
	}
	items = append(items, s.farRows(v)...)
	if v.State == core.Running && core.FirewallText(s.wall) != "" {
		items = append(items, item{key: "wall", label: "Dejar entrar a mis amigos", value: "permitirlo en el firewall", enter: s.openWall})
	}
	if v.State == core.Stopped && s.srv.CanOfferBedrock() {
		items = append(items, item{key: "bedrock", label: core.BedrockTitle, value: "celular, tablet o Windows", enter: func() tea.Cmd {
			s.u.push(newDialog(s.u, core.BedrockTitle, s.srv.BedrockAskText(),
				item{label: "Dejarlos entrar", enter: func() tea.Cmd {
					s.u.pop()
					if err := s.srv.LetBedrockIn(); err != nil {
						return s.u.fail(err)
					}
					return nil
				}},
				item{label: "Volver", enter: func() tea.Cmd { s.u.pop(); return nil }}))
			return nil
		}})
	}
	if v.State == core.Stopped || v.State == core.Running {
		items = append(items, item{key: "backups", label: "Copias de seguridad", value: "guardar o restaurar el mundo", enter: func() tea.Cmd {
			b := &backupsScreen{u: s.u, srv: s.srv}
			s.u.push(b)
			return b.load()
		}})
	}
	if v.State == core.Stopped {
		items = append(items,
			item{key: "settings", label: "Ajustes", value: "nombre, modo, dificultad, puerto…", enter: s.settings})
	}
	if kinds := s.srv.AddonKinds(); len(kinds) > 0 && v.State == core.Stopped {
		label := strings.ToUpper(kinds[0].Many[:1]) + kinds[0].Many[1:]
		if len(kinds) > 1 {
			label = "Mods y plugins"
		}
		items = append(items, item{key: "addons", label: label, value: "buscar, instalar o quitar", enter: func() tea.Cmd {
			s.u.push(&addonsScreen{u: s.u, srv: s.srv})
			return nil
		}})
	}
	if v.State == core.Stopped && !v.Pure() {
		items = append(items,
			item{key: "version", label: "Cambiar versión", value: v.Version, enter: s.changeVersion},
			item{key: "type", label: "Cambiar tipo", value: providerName(v.Provider), enter: s.changeType})
	}
	items = append(items, item{key: "report", label: "Reportar un problema", value: "prepara el texto para mandarlo", enter: func() tea.Cmd { return s.u.report(s.srv) }})
	del := item{key: "delete", label: "Eliminar servidor", value: "borra también su mundo", gap: true, enter: func() tea.Cmd {
		s.u.toast = "" // que no quede "detén el servidor" de un intento anterior
		s.u.push(&deleteScreen{u: s.u, srv: s.srv, copy: true})
		return nil
	}}
	if v.State != core.Stopped {
		del.value = "detén el servidor primero"
		del.enter = func() tea.Cmd { return s.u.notify("Detén el servidor antes de eliminarlo", true) }
	}
	items = append(items, del)
	return append(items, item{key: "back", label: "Volver", enter: func() tea.Cmd { s.u.pop(); return nil }})
}

func (s *serverScreen) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(wallMsg); ok {
		if m.srv == s.srv {
			s.wall = m.r
		}
		return nil
	}
	if m, ok := msg.(farMsg); ok {
		if m.err != nil {
			return s.u.fail(m.err)
		}
		return nil
	}
	if m, ok := msg.(wallDoneMsg); ok {
		if m.err != nil {
			return s.u.fail(m.err)
		}
		return tea.Batch(s.checkWall(), s.u.notify("Listo: tus amigos ya pueden entrar", false))
	}
	var check tea.Cmd
	if st := s.srv.Snapshot().State; st != s.state || st == core.Running && !s.checked {
		s.state, s.ips, s.wall, s.checked = st, lan.Addresses(), firewall.Report{}, st == core.Running
		if s.checked {
			check = s.checkWall()
		}
	}
	s.menu.set(s.rows())
	return tea.Batch(check, s.menu.update(msg))
}

func (s *serverScreen) view(w, h int) string {
	s.menu.set(s.rows())
	cw := min(w, 76)
	card := s.card(cw)
	if height(card)+1+len(s.menu.items) > h {
		card = s.brief(cw)
	}
	return card + "\n\n" + s.menu.view(s.u, w, h-height(card)-1)
}

// brief resume la tarjeta para ventanas bajas.
func (s *serverScreen) brief(w int) string {
	v := s.srv.Snapshot()
	icon, state := s.u.status(v.State)
	line := icon + " " + state
	switch {
	case v.State == core.Running:
		line += "  " + s.u.th.Selected.Render(s.address(v.Port)) + fmt.Sprintf("  %d jugando", len(v.Players))
	case v.Total > 0:
		line += fmt.Sprintf("  %s: %d %%", v.Message, v.Done*100/v.Total)
	case v.Err != nil:
		return line + "\n" + s.u.th.Red.Render(wrap("✗ "+v.Err.Error(), w))
	case v.Message != "":
		line += "  " + v.Message
	}
	return line
}

func (s *serverScreen) card(w int) string {
	u, v := s.u, s.srv.Snapshot()
	icon, state := u.status(v.State)
	inner := w - 4
	lines := []string{icon + " " + state + u.th.Dim.Render("  "+providerName(v.Provider)+" "+v.Version)}
	border := u.th.Dim
	switch {
	case v.State == core.Running:
		border = u.th.Accent
		lines = append(lines, "")
		if v.Remote {
			lines = append(lines, u.th.Selected.Render(core.FarTitle), farState(u, v), "")
			if a := s.address(v.Port); a != "" {
				lines = append(lines, u.th.Dim.Render("Para ti, en tu casa    "+a))
			}
		} else {
			if a := s.address(v.Port); a != "" {
				lines = append(lines, u.th.Dim.Render("Tus amigos entran con  ")+u.th.Selected.Render(a))
				for _, ip := range s.ips[1:] {
					lines = append(lines, u.th.Dim.Render(fmt.Sprintf("  o, si no funciona,    %s:%d", ip, v.Port)))
				}
			} else {
				lines = append(lines, u.th.Gold.Render("▲ Sin red: conecta este equipo al WiFi o por cable"))
			}
			if !v.Pure() {
				lines = append(lines, u.th.Dim.Render("Tú, en este equipo     ")+fmt.Sprintf("localhost:%d", v.Port))
			}
		}
		playing := "nadie todavía"
		if len(v.Players) > 0 {
			playing = strings.Join(v.Players, ", ")
		}
		lines = append(lines, u.th.Dim.Render("Jugando                ")+playing)
		if v.Pure() && !v.Remote {
			lines = append(lines, u.th.Dim.Render(wrap(core.BedrockHow, inner)))
		} else if s.address(v.Port) != "" && !v.Remote {
			lines = append(lines, u.th.Dim.Render("En Minecraft: Multijugador > Conexión directa"))
			if v.Bedrock != 0 {
				lines = append(lines, "", u.th.Dim.Render("Celular o Windows      ")+u.th.Selected.Render(core.BedrockAddress(s.ips[0], v.Bedrock)),
					u.th.Dim.Render(wrap(core.BedrockHow, inner)))
			}
		}
		if text := core.FirewallText(s.wall); text != "" {
			lines = append(lines, u.th.Gold.Render(wrap("▲ "+text, inner)))
		}
		if v.Saving {
			lines = append(lines, "", u.spin()+" Copiando el mundo…")
		}
	case v.State != core.Stopped:
		border = u.th.Gold
		lines = append(lines, "", v.Message+"…")
		if v.Total > 0 {
			lines = append(lines, u.bar(v.Done, v.Total, inner), u.th.Dim.Render(core.Size(v.Done)+" de "+core.Size(v.Total)))
		}
	case v.Err != nil:
		border = u.th.Red
		lines = append(lines, "", u.th.Red.Render(wrap("✗ "+v.Err.Error(), inner)))
	case v.Message != "":
		lines = append(lines, "", wrap(v.Message, inner))
	}
	return u.box(strings.Join(lines, "\n"), border, w)
}

func (s *serverScreen) start() tea.Cmd {
	err := s.srv.Start()
	var busy *core.PortBusyError
	if errors.As(err, &busy) {
		port := s.srv.FreePort()
		s.u.push(newDialog(s.u, "Puerto ocupado",
			fmt.Sprintf("El puerto %d ya lo usa otro programa u otro servidor.", busy.Port),
			item{label: fmt.Sprintf("Usar el puerto %d, que está libre", port), enter: func() tea.Cmd {
				s.u.pop()
				set, err := s.srv.Settings()
				if err == nil {
					set.Port = port
					_, err = s.srv.UpdateSettings(set)
				}
				if err == nil {
					err = s.srv.Start()
				}
				if err != nil {
					return s.u.fail(err)
				}
				return nil
			}},
			item{label: "Volver sin iniciar", enter: func() tea.Cmd { s.u.pop(); return nil }}))
		return nil
	}
	if err != nil {
		return s.u.fail(err)
	}
	return nil
}

func (s *serverScreen) stop() tea.Cmd {
	if err := s.srv.Stop(); err != nil {
		return s.u.fail(err)
	}
	return nil
}

func (s *serverScreen) settings() tea.Cmd {
	set, err := s.srv.Settings()
	if err != nil {
		return s.u.fail(err)
	}
	v := s.srv.Snapshot()
	screen := newSettings(s.u, set, s.srv.HasWorld(), func(set core.Settings) tea.Cmd {
		s.u.popTo(len(s.u.stack) - 1)
		// Puede copiar el mundo, asi que no se hace en el hilo de la pantalla.
		return func() tea.Msg {
			path, err := s.srv.UpdateSettings(set)
			switch {
			case err != nil:
				return toastMsg{err.Error(), true}
			case path != "":
				return toastMsg{"Ajustes guardados. Copia del mundo: " + path, false}
			}
			return toastMsg{"Ajustes guardados", false}
		}
	})
	screen.pure = v.Pure()
	screen.noBedrock = core.BedrockReason(v.Provider, v.Version)
	s.u.push(screen)
	return nil
}

func (s *serverScreen) changeVersion() tea.Cmd {
	v := s.srv.Snapshot()
	prov, err := provider.Get(v.Provider)
	if err != nil {
		return s.u.fail(err)
	}
	return openVersions(s.u, prov, v.Version, false, func(to string) tea.Cmd { return s.confirmChange(prov, to) })
}

func (s *serverScreen) changeType() tea.Cmd {
	v := s.srv.Snapshot()
	pickType(s.u, v.Provider, false, func(p provider.Provider) tea.Cmd {
		if p.ID() == v.Provider {
			return s.u.notify("El servidor ya es de tipo "+p.Name(), false)
		}
		return openVersions(s.u, p, v.Version, true, func(to string) tea.Cmd { return s.confirmChange(p, to) })
	})
	return nil
}

func (s *serverScreen) confirmChange(prov provider.Provider, to string) tea.Cmd {
	v := s.srv.Snapshot()
	if prov.ID() == "vanilla" && v.Provider == prov.ID() && to == v.Version {
		return s.u.notify("El servidor ya usa la versión "+to, false)
	}
	c := s.srv.DescribeChange(s.u.versions[prov.ID()], prov, to)
	text := c.Text
	for _, r := range c.Risks {
		text += "\n\n▲ " + r
	}
	s.u.push(newDialog(s.u, c.Title, text,
		item{label: "Cancelar", enter: func() tea.Cmd { s.u.pop(); return nil }},
		item{label: c.Button, enter: func() tea.Cmd {
			s.u.pop()
			if err := s.srv.Change(prov, to); err != nil {
				return s.u.fail(err)
			}
			return nil
		}}))
	return nil
}

// players gestiona a los jugadores con el servidor en linea.
type players struct {
	u    *ui
	srv  *core.Server
	menu menu
}

func newPlayers(u *ui, srv *core.Server) *players { return &players{u: u, srv: srv} }

func (p *players) title() string { return "Jugadores" }
func (p *players) help() []hint  { return menuHelp }

func (p *players) rows() []item {
	var items []item
	v := p.srv.Snapshot()
	for _, k := range v.Knocks {
		name, enter := k.Name, func() tea.Cmd { p.knock(k); return nil }
		if name == "" {
			name, enter = "Alguien", func() tea.Cmd { p.srv.Forget(""); return p.u.notify(core.KnockNobody, false) }
		}
		items = append(items, item{key: "k:" + k.Name, icon: p.u.th.Gold.Render("▲"), label: name, value: core.KnockText(k), enter: enter})
	}
	for _, name := range v.Players {
		items = append(items, item{key: "p:" + name, icon: p.u.th.Accent.Render("●"), label: name, value: "jugando",
			enter: func() tea.Cmd { p.actions(name); return nil }})
	}
	white := "no"
	if set, err := p.srv.Settings(); err == nil {
		white = yesNo(set.Whitelist)
	}
	names, _ := p.srv.Allowed()
	for i, a := range names {
		about := "en tu lista"
		if a.NotYet {
			about = "en tu lista, aún no ha entrado"
		}
		items = append(items, item{key: "w:" + a.Name, label: a.Name, value: about, gap: i == 0, enter: func() tea.Cmd { p.actions(a.Name); return nil }})
	}
	for _, name := range p.srv.Blocked() {
		items = append(items, item{key: "b:" + name, icon: p.u.th.Red.Render("✗"), label: name, value: "bloqueado", enter: func() tea.Cmd { p.actions(name); return nil }})
	}
	return append(items,
		item{key: "other", label: "Otro jugador…", value: "escribir su nombre", gap: true, enter: func() tea.Cmd {
			p.u.push(newPrompt(p.u, "Otro jugador", "Nombre del jugador, igual que en el juego:", "", func(n string) (tea.Cmd, error) {
				if err := p.srv.CheckPlayer(n); err != nil {
					return nil, err
				}
				p.u.pop()
				p.actions(n)
				return nil, nil
			}))
			return nil
		}},
		item{key: "white", label: "Whitelist", value: white, enter: func() tea.Cmd {
			return p.run(func() error { return p.srv.SetWhitelist(white != "sí") })
		}},
		item{key: "back", label: "Volver", gap: true, enter: func() tea.Cmd { p.u.pop(); return nil }})
}

func (p *players) update(msg tea.Msg) tea.Cmd {
	if p.srv.Snapshot().State != core.Running {
		p.u.pop()
		return p.u.notify("El servidor se apagó", true)
	}
	p.menu.set(p.rows())
	return p.menu.update(msg)
}

func (p *players) view(w, h int) string {
	p.menu.set(p.rows())
	head := "Elige un jugador para gestionarlo."
	v := p.srv.Snapshot()
	if len(v.Players) == 0 {
		head = "Todavía no hay nadie jugando."
	}
	if names, err := p.srv.Allowed(); err == nil && len(names) == 0 && len(v.Knocks) == 0 {
		if set, err := p.srv.Settings(); err == nil && set.Whitelist {
			head = core.ListEmpty
		}
	}
	head = wrap(head, w)
	return head + "\n\n" + p.menu.view(p.u, w, h-1-height(head))
}

// knock decide que hacer con quien intento entrar.
func (p *players) knock(k core.Knock) {
	do := func(done string, a core.PlayerAction) func() tea.Cmd {
		return func() tea.Cmd {
			p.u.pop()
			return p.runQuiet(k.Name+done, func() error { return p.srv.Player(a, k.Name) })
		}
	}
	p.u.push(newDialog(p.u, k.Name, core.KnockText(k)+". "+core.KnockHelp,
		item{label: core.KnockLet, enter: do(" ya está en tu lista", core.WhitelistAdd)},
		item{label: core.KnockBlock, enter: do(" está bloqueado", core.Ban)},
		item{label: "Ahora no", enter: func() tea.Cmd { p.u.pop(); p.srv.Forget(k.Name); return nil }}))
}

func (p *players) invite(name string) tea.Cmd {
	text, err := p.srv.FriendInvite(name)
	if err != nil {
		return p.u.fail(err)
	}
	return tea.Batch(tea.SetClipboard(text), p.u.notify("Invitación de "+name+" enviada al portapapeles. Mándasela solo a esa persona.", false))
}

func (p *players) actions(name string) {
	do := func(label string, a core.PlayerAction) item {
		return item{key: string(a), label: label, enter: func() tea.Cmd {
			p.u.pop()
			switch a {
			case core.WhitelistAdd, core.WhitelistRemove:
				done := map[core.PlayerAction]string{core.WhitelistAdd: " ya está en tu lista", core.WhitelistRemove: " ya no está en tu lista"}[a]
				return p.runQuiet(name+done, func() error { return p.srv.Player(a, name) })
			}
			return p.run(func() error { return p.srv.Player(a, name) })
		}}
	}
	op := do("Hacer admin", core.Op)
	if set, err := p.srv.Settings(); err != nil || set.NonPremium {
		grant := op.enter
		op.enter = func() tea.Cmd {
			p.u.push(newDialog(p.u, "Hacer admin",
				"En modo no premium, cualquiera que entre con el nombre "+name+" será admin.",
				item{label: "Cancelar", enter: func() tea.Cmd { p.u.pop(); return nil }},
				item{label: "Hacer admin a " + name, enter: func() tea.Cmd { p.u.pop(); return grant() }}))
			return nil
		}
	}
	items := []item{op, do("Quitar admin", core.Deop), do("Expulsar", core.Kick), do("Bloquear", core.Ban), do("Desbloquear", core.Pardon),
		do("Agregar a tu lista", core.WhitelistAdd), do("Quitar de tu lista", core.WhitelistRemove)}
	if v := p.srv.Snapshot(); v.FarPersonal && v.FarAddress != "" {
		items = append(items, item{label: "Copiar su invitación", enter: func() tea.Cmd { p.u.pop(); return p.invite(name) }})
	}
	p.u.push(newDialog(p.u, name, "¿Qué quieres hacer con "+name+"?", items...))
}

func (p *players) runQuiet(done string, send func() error) tea.Cmd {
	if err := send(); err != nil {
		return p.u.fail(err)
	}
	return p.u.notify(done, false)
}

// run manda un comando y muestra lo que contesta el servidor.
func (p *players) run(send func() error) tea.Cmd {
	return func() tea.Msg {
		reply, err := p.srv.Ask(send)
		switch {
		case err != nil:
			return toastMsg{err.Error(), true}
		case reply == "":
			return toastMsg{"Comando enviado", false}
		}
		return toastMsg{"El servidor responde: " + reply, false}
	}
}
