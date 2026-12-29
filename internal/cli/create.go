package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/Minecraft-LAN-Mode/internal/config"
	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
	"github.com/galleto/Minecraft-LAN-Mode/internal/sysinfo"
	"github.com/galleto/Minecraft-LAN-Mode/internal/world"
)

// create reune lo necesario para un servidor nuevo en una sola pantalla.
type create struct {
	u       *ui
	prov    provider.Provider
	set     core.Settings
	version string // vacia: la recomendada
	err     error
	menu    menu

	world *world.World // nil: mundo nuevo
	owner string       // jugador que recibe los datos del dueño; vacio: nadie
}

func openCreate(u *ui) tea.Cmd {
	u.push(newDialog(u, "Crear servidor", "¿Con qué mundo quieres empezar?",
		item{label: "Mundo nuevo", value: "empezar de cero", enter: func() tea.Cmd {
			u.pop()
			return openForm(u, nil, "")
		}},
		item{label: "Importar mi mundo", value: "una carpeta o un .zip, también desde una USB", enter: func() tea.Cmd {
			depth := len(u.stack) - 1
			return openBrowser(u, func(w *world.World) tea.Cmd {
				if !w.HasOwner {
					u.popTo(depth)
					return openForm(u, w, "")
				}
				var p *prompt
				p = newPrompt(u, "Tu jugador", ownerQuestion, "", func(name string) (tea.Cmd, error) {
					if name != "" {
						if err := core.CheckPlayerName(name); err != nil {
							return nil, err
						}
					}
					p.onClose = nil // el mundo pasa al formulario
					u.popTo(depth)
					return openForm(u, w, name), nil
				})
				p.onClose = func() { w.Close() }
				u.push(p)
				return nil
			})
		}}))
	return nil
}

const ownerQuestion = "Este mundo guarda el inventario y la posición de su dueño. ¿Cuál es tu nombre de jugador? " +
	"Escríbelo igual que en el juego, con sus mayúsculas. Déjalo vacío si no quieres conservarlos."

func openForm(u *ui, w *world.World, owner string) tea.Cmd {
	c := &create{u: u, prov: provider.All()[0], set: core.DefaultSettings(), world: w, owner: owner}
	_, c.set.RAMMB = sysinfo.ServerRAM(sysinfo.MemoryMB())
	c.set.Port = u.app.FreePort()
	if w != nil {
		next := c.set
		next.Name = printable(w.Name)
		if r := []rune(next.Name); len(r) > 50 {
			next.Name = string(r[:50])
		}
		if next.Validate() == nil {
			c.set = next
		}
		if w.Gamemode != "" {
			c.set.Gamemode = w.Gamemode
		}
		if w.Difficulty != "" {
			c.set.Difficulty = w.Difficulty
		}
	}
	c.menu.set(c.rows())
	u.push(c)
	if u.versions == nil {
		return loadVersions(c.prov)
	}
	return nil
}

func (c *create) title() string { return "Crear servidor" }
func (c *create) help() []hint  { return menuHelp }
func (c *create) loading() bool { return c.u.versions == nil && c.err == nil }

func (c *create) close() {
	if c.world != nil {
		c.world.Close()
	}
}

// chosen es la version que se usara; vacia si aun no se conocen.
func (c *create) chosen() string {
	switch {
	case c.version != "" || c.u.versions == nil:
		return c.version
	case c.world != nil:
		return provider.ForWorld(c.u.versions, c.world.Version)
	}
	return provider.Latest(c.u.versions)
}

func (c *create) rows() []item {
	version := c.chosen()
	switch {
	case version == "" && c.err != nil:
		version = "sin conexión: pulsa Enter para reintentar"
	case version == "":
		version = "buscando…"
	case c.world != nil && version == provider.Match(c.u.versions, c.world.Version):
		version += " (la de tu mundo, recomendada)"
	case c.version == "":
		version = "última (" + version + ")"
	}
	items := []item{
		{key: "go", icon: c.u.th.Accent.Render("✓"), label: "Crear e iniciar", enter: c.confirm},
		{key: "name", label: "Nombre", value: c.set.Name, gap: true, enter: func() tea.Cmd {
			editName(c.u, &c.set)
			return nil
		}},
		{key: "version", label: "Versión", value: version, enter: func() tea.Cmd {
			c.err = nil
			return openVersions(c.u, c.prov, c.chosen(), func(id string) tea.Cmd { c.version = id; return nil })
		}},
	}
	if c.world != nil && c.world.HasOwner {
		owner := c.owner
		if owner == "" {
			owner = "no conservar inventario ni posición"
		}
		items = append(items, item{key: "owner", label: "Tu jugador", value: owner, enter: func() tea.Cmd {
			c.u.push(newPrompt(c.u, "Tu jugador", ownerQuestion, c.owner, func(name string) (tea.Cmd, error) {
				if name != "" {
					if err := core.CheckPlayerName(name); err != nil {
						return nil, err
					}
				}
				c.owner = name
				return nil, nil
			}))
			return nil
		}})
	}
	return append(items,
		nonPremiumRow(c.u, &c.set),
		item{key: "more", label: "Más ajustes", value: "modo, dificultad, RAM…", enter: func() tea.Cmd {
			s := newSettings(c.u, c.set, c.world != nil, func(s core.Settings) tea.Cmd { c.set = s; c.u.pop(); return nil })
			s.creating = true
			c.u.push(s)
			return nil
		}})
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

// risks son los avisos que hay que aceptar antes de crear.
func (c *create) risks() []string {
	w := c.world
	if w == nil {
		return nil
	}
	var out []string
	if v := c.chosen(); v != "" && provider.OlderThanWorld(c.u.versions, v, w.Version, w.DataVersion) {
		out = append(out, fmt.Sprintf("La versión %s es más antigua que tu mundo (%s): lo más probable es que no abra o pierda cosas.", v, orUnknown(w.Version)))
	}
	if len(w.Mods) > 0 {
		out = append(out, "Este mundo parece usar mods ("+printable(strings.Join(w.Mods, ", "))+"). El servidor es "+c.prov.Name()+
			", sin mods: lo que venga de ellos puede desaparecer o impedir que abra.")
	}
	if w.ServerType != "" {
		out = append(out, "Este mundo viene de un servidor "+printable(w.ServerType)+
			", que puede guardar el Nether y el End en otras carpetas. Solo se importa la que elegiste.")
	}
	return out
}

func orUnknown(v string) string {
	if v == "" {
		return "versión desconocida"
	}
	return printable(v)
}

func (c *create) view(w, h int) string {
	c.menu.set(c.rows())
	head := "Ya está todo listo. Cambia solo lo que quieras."
	var notes []string
	for _, r := range c.risks() {
		notes = append(notes, "▲ "+r)
	}
	if c.world != nil {
		head = fmt.Sprintf("Mundo: %s · %s · %s", printable(c.world.Name), orUnknown(c.world.Version), size(c.world.Size))
		if v := c.chosen(); v != "" && len(notes) == 0 && v != provider.Match(c.u.versions, c.world.Version) {
			notes = append(notes, "La copia del mundo se actualizará a la "+v+". El original no se toca.")
		}
		if !c.world.HasOwner {
			notes = append(notes, "Este mundo no trae datos de un dueño. Los jugadores que ya tuviera se conservan.")
		}
	}
	if c.set.NonPremium {
		notes = append(notes, "▲ "+core.NonPremiumWarning)
	}
	head = wrap(head, w) + "\n\n"
	room := h - height(head) + 1
	need := len(c.menu.items) + 1
	// Las filas siempre caben antes que las notas; los riesgos se repiten al crear.
	tail := ""
	for _, n := range notes {
		next := tail + "\n\n" + c.u.th.Gold.Render(wrap(n, min(w, 76)))
		if need+height(next)-1 > room {
			break
		}
		tail = next
	}
	if need > room {
		head, room = "", h
	}
	return head + c.menu.view(c.u, w, room-height(tail)+1) + tail
}

func size(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", max(1, n>>10))
	}
	if n < 1<<30 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

func (c *create) confirm() tea.Cmd {
	if c.chosen() == "" {
		if c.err != nil {
			c.err = nil
			return loadVersions(c.prov)
		}
		return c.u.notify("Espera un momento: se están buscando las versiones", false)
	}
	risks := c.risks()
	if len(risks) == 0 {
		return c.askEULA()
	}
	c.u.push(newDialog(c.u, "Antes de seguir", "▲ "+strings.Join(risks, "\n\n▲ ")+"\n\nTu mundo original no se toca en ningún caso.",
		item{label: "Volver", enter: func() tea.Cmd { c.u.pop(); return nil }},
		item{label: "Seguir de todos modos", enter: func() tea.Cmd { c.u.pop(); return c.askEULA() }}))
	return nil
}

func (c *create) askEULA() tea.Cmd {
	c.u.push(newDialog(c.u, "EULA",
		"Minecraft exige aceptar su acuerdo de licencia (EULA). Léelo aquí:\n\n"+config.EULAURL,
		item{label: "No acepto, volver", enter: func() tea.Cmd { c.u.pop(); return nil }},
		item{label: "La he leído y la acepto", enter: func() tea.Cmd {
			c.u.pop()
			o := core.CreateOptions{Settings: c.set, Provider: c.prov.ID(), Version: c.chosen(), AcceptEULA: true}
			if c.world != nil {
				return startImport(c, o)
			}
			srv, err := c.u.app.Create(o)
			if err != nil {
				return c.u.fail(err)
			}
			return c.u.created(srv)
		}}))
	return nil
}

// created abre el servidor recien creado y lo inicia.
func (u *ui) created(srv *core.Server) tea.Cmd {
	u.popTo(1)
	s := newServerScreen(u, srv)
	u.push(s)
	return s.start()
}

// importing muestra la copia de un mundo.
type importing struct {
	u           *ui
	cancel      context.CancelFunc
	done, total int64
	canceled    bool
}

type (
	copyMsg struct {
		s           *importing
		done, total int64
	}
	importedMsg struct {
		s   *importing
		srv *core.Server
		err error
	}
)

func startImport(c *create, o core.CreateOptions) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	s := &importing{u: c.u, cancel: cancel, total: c.world.Size}
	c.u.push(s)
	w, owner, app, send := c.world, c.owner, c.u.app, c.u.send
	return func() tea.Msg {
		defer cancel()
		srv, err := app.CreateFromWorld(ctx, o, w, owner, func(done, total int64) { send(copyMsg{s, done, total}) })
		return importedMsg{s, srv, err}
	}
}

func (s *importing) title() string { return "Importando" }
func (s *importing) loading() bool { return true }
func (s *importing) help() []hint  { return []hint{{"Esc", "cancelar"}} }
func (s *importing) back() bool    { s.canceled = true; s.cancel(); return true }

func (s *importing) update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case copyMsg:
		s.done, s.total = m.done, m.total
	case importedMsg:
		switch {
		case errors.Is(m.err, context.Canceled):
			s.u.pop()
			return s.u.notify("Importación cancelada. No quedó nada a medias.", false)
		case m.err != nil:
			s.u.pop()
			return s.u.fail(m.err)
		}
		return s.u.created(m.srv)
	}
	return nil
}

func (s *importing) view(w, h int) string {
	if s.canceled {
		return s.u.spin() + " Cancelando…"
	}
	out := s.u.spin() + " Copiando tu mundo. El original no se modifica."
	if s.total > 0 {
		out += "\n\n" + s.u.bar(min(s.done, s.total), s.total, min(w, 76)) + "\n" +
			s.u.th.Dim.Render(size(s.done)+" de "+size(s.total))
	}
	return out
}
