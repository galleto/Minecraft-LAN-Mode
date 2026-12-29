package cli

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/galleto/Minecraft-LAN-Mode/internal/config"
	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
	"github.com/galleto/Minecraft-LAN-Mode/internal/sysinfo"
)

type home struct {
	u    *ui
	menu menu
}

func newHome(u *ui) *home { return &home{u: u} }

func (s *home) title() string { return "" }
func (s *home) help() []hint {
	return []hint{{"↑↓", "moverse"}, {"Enter", "elegir"}, {"Esc", "salir"}}
}

func (s *home) rows() []item {
	var items []item
	for _, srv := range s.u.app.Servers() {
		v := srv.Snapshot()
		icon, state := s.u.status(v.State)
		items = append(items, item{key: v.ID, icon: icon, label: v.Name,
			value: ansiJoin(providerName(v.Provider)+" "+v.Version, state),
			enter: func() tea.Cmd { s.u.push(newServerScreen(s.u, srv)); return nil }})
	}
	return append(items,
		item{key: "+", icon: s.u.th.Accent.Render("+"), label: "Crear servidor", gap: true,
			enter: func() tea.Cmd { return openCreate(s.u) }},
		item{key: "x", icon: s.u.th.Dim.Render("✗"), label: "Salir",
			enter: func() tea.Cmd { s.u.confirmQuit(); return nil }})
}

func ansiJoin(parts ...string) string { return strings.Join(parts, "  ") }

func (s *home) update(msg tea.Msg) tea.Cmd {
	s.menu.set(s.rows())
	return s.menu.update(msg)
}

func (s *home) view(w, h int) string {
	s.menu.set(s.rows())
	head := s.u.th.Bold.Render("L A N   M O D E") + s.u.th.Dim.Render("   by Galleto") + "\n\n"
	if len(s.u.app.Servers()) == 0 {
		head += wrap("Todavía no hay ningún servidor. Pulsa Enter para crear el primero.", w) + "\n\n"
	}
	// El logo mas grande que quepa sin tapar el menu.
	for _, logo := range []string{s.u.th.bigLogo("MINECRAFT"), s.u.th.logo("MINECRAFT", s.u.opts.ASCII)} {
		if lipgloss.Width(logo) <= w && height(logo)+1+height(head)+len(s.menu.items) <= h {
			head = logo + "\n\n" + head
			break
		}
	}
	return head + s.menu.view(s.u, w, h-height(head)+1)
}

func providerName(id string) string {
	if p, err := provider.Get(id); err == nil {
		return p.Name()
	}
	return id
}

// create reune lo necesario para un servidor nuevo en una sola pantalla.
type create struct {
	u       *ui
	prov    provider.Provider
	set     core.Settings
	version string // vacia: la ultima
	err     error
	menu    menu
}

func openCreate(u *ui) tea.Cmd {
	c := &create{u: u, prov: provider.All()[0], set: core.DefaultSettings()}
	_, c.set.RAMMB = sysinfo.ServerRAM(sysinfo.MemoryMB())
	c.set.Port = u.app.FreePort()
	c.menu.set(c.rows())
	c.menu.selectKey("go")
	u.push(c)
	if u.versions == nil {
		return loadVersions(c.prov)
	}
	return nil
}

func (c *create) title() string { return "Crear servidor" }
func (c *create) help() []hint  { return menuHelp }
func (c *create) loading() bool { return c.u.versions == nil && c.err == nil }

func (c *create) rows() []item {
	version := c.version
	if version == "" {
		switch {
		case c.err != nil:
			version = "sin conexión: pulsa Enter para reintentar"
		case c.u.versions == nil:
			version = "buscando la última…"
		default:
			version = "última (" + provider.Latest(c.u.versions) + ")"
		}
	}
	return []item{
		{key: "go", icon: c.u.th.Accent.Render("✓"), label: "Crear e iniciar", enter: c.askEULA},
		{key: "name", label: "Nombre", value: c.set.Name, gap: true, enter: func() tea.Cmd {
			editName(c.u, &c.set)
			return nil
		}},
		{key: "version", label: "Versión", value: version, enter: func() tea.Cmd {
			c.err = nil
			return openVersions(c.u, c.prov, c.version, func(id string) tea.Cmd { c.version = id; return nil })
		}},
		nonPremiumRow(c.u, &c.set),
		{key: "more", label: "Más ajustes", value: "modo, dificultad, RAM, semilla…", enter: func() tea.Cmd {
			c.u.push(newSettings(c.u, c.set, false, func(s core.Settings) tea.Cmd { c.set = s; c.u.pop(); return nil }))
			return nil
		}},
	}
}

func (c *create) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(versionsMsg); ok {
		if c.err = m.err; m.err != nil {
			return c.u.fail(m.err)
		}
		c.u.versions = m.all
		return nil
	}
	c.menu.set(c.rows())
	return c.menu.update(msg)
}

func (c *create) view(w, h int) string {
	c.menu.set(c.rows())
	head := wrap("Ya está todo listo. Cambia solo lo que quieras.", w) + "\n\n"
	tail := ""
	if c.set.NonPremium {
		tail = "\n\n" + c.u.th.Gold.Render(lipgloss.Wrap("▲ "+core.NonPremiumWarning, min(w, 76), ""))
	}
	room := h - height(head) + 1
	if room-height(tail)+1 < len(c.menu.items)+1 {
		// No cabe todo: el aviso tambien sale en Ajustes al elegir esa opcion.
		tail = ""
		if len(c.menu.items)+1 > room {
			head, room = "", h
		}
	} else {
		room -= height(tail) - 1
	}
	return head + c.menu.view(c.u, w, room) + tail
}

func (c *create) askEULA() tea.Cmd {
	version := c.version
	if version == "" {
		if c.u.versions == nil {
			if c.err != nil {
				c.err = nil
				return loadVersions(c.prov)
			}
			return c.u.notify("Espera un momento: se está buscando la última versión", false)
		}
		version = provider.Latest(c.u.versions)
	}
	c.u.push(newDialog(c.u, "EULA",
		"Minecraft exige aceptar su acuerdo de licencia (EULA). Léelo aquí:\n\n"+config.EULAURL,
		item{label: "No acepto, volver", enter: func() tea.Cmd { c.u.pop(); return nil }},
		item{label: "La he leído y la acepto", enter: func() tea.Cmd {
			c.u.pop()
			srv, err := c.u.app.Create(core.CreateOptions{Settings: c.set, Provider: c.prov.ID(), Version: version, AcceptEULA: true})
			if err != nil {
				return c.u.fail(err)
			}
			c.u.popTo(1)
			s := newServerScreen(c.u, srv)
			c.u.push(s)
			return s.start()
		}}))
	return nil
}
