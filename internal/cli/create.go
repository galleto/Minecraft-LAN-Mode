package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/sysinfo"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// create reune lo necesario para un servidor nuevo en una sola pantalla.
type create struct {
	u       *ui
	prov    provider.Provider
	bedrock bool // quien lo crea juega en Bedrock
	set     core.Settings
	version string // vacia: la recomendada
	err     error
	menu    menu

	world *world.World // nil: mundo nuevo
	owner string       // jugador que recibe los datos del dueño; vacio: nadie
}

func openCreate(u *ui) tea.Cmd {
	pick := func(bedrock bool) func() tea.Cmd {
		return func() tea.Cmd {
			u.pop()
			if bedrock { // importar es para mundos de Java
				return openForm(u, nil, "", true)
			}
			return openWorld(u)
		}
	}
	u.push(newDialog(u, "Crear servidor", core.EditionAsk,
		item{label: "Java", value: core.JavaEdition, enter: pick(false)},
		item{label: "Bedrock", value: core.BedrockEdition, enter: pick(true)}))
	return nil
}

func openWorld(u *ui) tea.Cmd {
	u.push(newDialog(u, "Crear servidor", "¿Con qué mundo quieres empezar?",
		item{label: "Mundo nuevo", value: "empezar de cero", enter: func() tea.Cmd {
			u.pop()
			return openForm(u, nil, "", false)
		}},
		item{label: "Importar mi mundo", value: "una carpeta o un .zip, también desde una USB", enter: func() tea.Cmd {
			depth := len(u.stack) - 1
			return openBrowser(u, func(w *world.World) tea.Cmd {
				if !w.HasOwner {
					u.popTo(depth)
					return openForm(u, w, "", false)
				}
				var p *prompt
				p = newPrompt(u, "Tu jugador", core.OwnerQuestion, "", func(name string) (tea.Cmd, error) {
					if name != "" {
						if err := core.CheckPlayerName(name); err != nil {
							return nil, err
						}
					}
					p.onClose = nil // el mundo pasa al formulario
					u.popTo(depth)
					return openForm(u, w, name, false), nil
				})
				p.onClose = func() { w.Close() }
				u.push(p)
				return nil
			})
		}}))
	return nil
}

func openForm(u *ui, w *world.World, owner string, bedrock bool) tea.Cmd {
	c := &create{u: u, prov: provider.All()[0], bedrock: bedrock, set: core.DefaultSettings(), world: w, owner: owner}
	_, c.set.RAMMB = sysinfo.ServerRAM(sysinfo.MemoryMB())
	c.set.Port = u.app.FreePort()
	if w != nil {
		c.set = c.set.ForWorld(w)
	}
	if bedrock {
		c.edition(false)
	}
	c.menu.set(c.rows())
	u.push(c)
	if c.versions() == nil {
		return loadVersions(c.prov)
	}
	return nil
}

// edition elige, para quien juega en Bedrock, si entran tambien los de Java.
func (c *create) edition(java bool) {
	if provider.BedrockSystem() != "" {
		java = true
	}
	c.set.Bedrock, c.set.NonPremium, c.version, c.err = java, java, "", nil
	if java {
		c.prov, _ = provider.Get("paper")
		c.set.Port = c.u.app.FreePort()
		return
	}
	c.prov, _ = provider.Get(provider.BedrockID)
	c.set.Port = c.u.app.FreeBedrockPort()
	if c.set.Gamemode == "spectator" {
		c.set.Gamemode = "survival"
	}
}

func (c *create) pure() bool { return c.prov.ID() == provider.BedrockID }

func (c *create) title() string { return "Crear servidor" }
func (c *create) help() []hint  { return menuHelp }
func (c *create) loading() bool { return c.versions() == nil && c.err == nil }

func (c *create) versions() []provider.Version { return c.u.versions[c.prov.ID()] }

// setType cambia el tipo de servidor y conserva la version si tambien la tiene.
func (c *create) setType(p provider.Provider) tea.Cmd {
	c.prov, c.err = p, nil
	if c.versions() == nil {
		return loadVersions(p)
	}
	c.checkVersion()
	return nil
}

func (c *create) checkVersion() {
	if _, ok := provider.Find(c.versions(), c.version); !ok {
		c.version = ""
	}
}

func (c *create) close() {
	if c.world != nil {
		c.world.Close()
	}
}

// chosen es la version que se usara; vacia si aun no se conocen.
func (c *create) chosen() string {
	switch {
	case c.version != "" || c.versions() == nil:
		return c.version
	case c.world != nil:
		return provider.ForWorld(c.versions(), c.world.Version)
	}
	return provider.Latest(c.versions())
}

func (c *create) rows() []item {
	version := c.chosen()
	switch {
	case version == "" && c.err != nil:
		version = "sin conexión: pulsa Enter para reintentar"
	case version == "":
		version = "buscando…"
	case c.world != nil && version == provider.Match(c.versions(), c.world.Version):
		version += " (la de tu mundo, recomendada)"
	case c.version == "":
		version = "última (" + version + ")"
		if all := c.versions(); len(all) > 0 && provider.Latest(all) != provider.Newest(all) {
			version = provider.Latest(all) + " (recomendada)"
		}
	}
	items := []item{
		{key: "go", icon: c.u.th.Accent.Render("✓"), label: "Crear e iniciar", enter: c.confirm},
		{key: "name", label: "Nombre", value: c.set.Name, gap: true, enter: func() tea.Cmd {
			editName(c.u, &c.set)
			return nil
		}},
		{key: "version", label: "Versión", value: version, enter: func() tea.Cmd {
			c.err = nil
			return openVersions(c.u, c.prov, c.chosen(), false, func(id string) tea.Cmd { c.version = id; return nil })
		}},
	}
	if c.bedrock {
		items = append(items, item{key: "also", label: "¿Entran los de Java?", value: yesNo(c.set.Bedrock) + " (se elige ahora, después no cambia)", enter: func() tea.Cmd {
			if why := provider.BedrockSystem(); why != "" {
				return c.u.notify(why+": entran los dos", false)
			}
			c.edition(!c.set.Bedrock)
			if c.versions() == nil {
				return loadVersions(c.prov)
			}
			return nil
		}})
	} else {
		items = append(items, item{key: "also", label: "¿Entran los de Bedrock?", value: yesNo(c.set.Bedrock) + " (celular, tablet, Windows)", enter: func() tea.Cmd {
			c.set.Bedrock = !c.set.Bedrock
			if !c.set.Bedrock {
				return nil
			}
			paper, _ := provider.Get("paper")
			return c.setType(paper)
		}})
	}
	if c.pure() {
		items = slices.DeleteFunc(items, func(i item) bool { return i.key == "version" }) // siempre la ultima
	} else {
		items = append(items, item{key: "type", label: "Tipo", value: c.prov.Name() + ": " + c.prov.About(), enter: func() tea.Cmd {
			if c.set.Bedrock {
				return c.u.notify(core.BedrockUses, false)
			}
			pickType(c.u, c.prov.ID(), c.setType)
			return nil
		}}, nonPremiumRow(c.u, &c.set))
	}
	if c.world != nil && c.world.HasOwner {
		owner := c.owner
		if owner == "" {
			owner = "no conservar inventario ni posición"
		}
		items = append(items, item{key: "owner", label: "Tu jugador", value: owner, enter: func() tea.Cmd {
			c.u.push(newPrompt(c.u, "Tu jugador", core.OwnerQuestion, c.owner, func(name string) (tea.Cmd, error) {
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
		item{key: "more", label: "Más ajustes", value: "modo, dificultad, puerto…", enter: func() tea.Cmd {
			s := newSettings(c.u, c.set, c.world != nil, func(s core.Settings) tea.Cmd { c.set = s; c.u.pop(); return nil })
			s.creating, s.pure = true, c.pure()
			c.u.push(s)
			return nil
		}})
}

func (c *create) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(versionsMsg); ok {
		if m.prov != c.prov.ID() {
			return nil
		}
		if c.err = m.err; m.err != nil {
			return c.u.fail(m.err)
		}
		c.checkVersion()
		return nil
	}
	c.menu.set(c.rows())
	return c.menu.update(msg)
}

// risks son los avisos que hay que aceptar antes de crear.
func (c *create) risks() []string {
	if c.world == nil {
		return nil
	}
	return core.ImportRisks(c.versions(), c.chosen(), c.prov.Name(), c.world)
}

// pickType elige Vanilla, Paper o Fabric.
func pickType(u *ui, current string, pick func(provider.Provider) tea.Cmd) {
	var items []item
	for _, p := range provider.All() {
		it := item{key: p.ID(), label: p.Name(), value: p.About(), enter: func() tea.Cmd { u.pop(); return pick(p) }}
		if p.ID() == current {
			it.icon = u.th.Accent.Render("●")
		}
		items = append(items, it)
	}
	d := newDialog(u, "Tipo de servidor", core.TypesText, items...)
	d.menu.selectKey(current)
	u.push(d)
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
	if c.pure() {
		head = core.BedrockPure
		if v := c.chosen(); v != "" {
			head += " Versión " + v + "."
		} else if c.err != nil {
			head += " Sin conexión: pulsa Crear para reintentar."
		}
		notes = append(notes, core.BedrockAccounts+".")
	}
	for _, r := range c.risks() {
		notes = append(notes, "▲ "+r)
	}
	if c.world == nil {
		for _, r := range core.VersionRisks(c.versions(), c.prov.Name(), c.chosen()) {
			notes = append(notes, "▲ "+r)
		}
	}
	if c.world != nil {
		head = fmt.Sprintf("Mundo: %s · %s · %s", printable(c.world.Name), orUnknown(c.world.Version), core.Size(c.world.Size))
		if v := c.chosen(); v != "" && len(notes) == 0 && v != provider.Match(c.versions(), c.world.Version) {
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

func (c *create) confirm() tea.Cmd {
	if c.chosen() == "" {
		if c.err != nil {
			c.err = nil
			return loadVersions(c.prov)
		}
		return c.u.notify("Espera un momento: se están buscando las versiones", false)
	}
	if why := core.BedrockReason(c.prov.ID(), c.chosen()); c.set.Bedrock && why != "" {
		return c.u.notify("Bedrock "+why, true)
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
			s.u.th.Dim.Render(core.Size(s.done)+" de "+core.Size(s.total))
	}
	return out
}
