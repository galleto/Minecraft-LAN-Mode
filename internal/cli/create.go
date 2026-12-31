package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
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
	wait  bool         // crear sin iniciar
	only  string       // unica version que admite mods y Bedrock a la vez
}

func openCreate(u *ui) tea.Cmd {
	u.push(newDialog(u, idioma.T("Crear servidor"), idioma.T(core.PlaceAsk),
		item{label: idioma.T(core.PlaceLocal), value: idioma.T("en tu mismo WiFi o router"), enter: func() tea.Cmd { u.pop(); return openEdition(u, false) }},
		item{label: idioma.T(core.PlaceRemote), value: strings.ToLower(idioma.T(core.RemoteSoon)), enter: func() tea.Cmd {
			u.pop()
			return tea.Batch(openEdition(u, true), u.notify(idioma.T(core.RemoteLimits), false))
		}},
		item{label: idioma.T(core.RemoteTry), value: idioma.T("para saber si podrás jugar a distancia"), gap: true, enter: func() tea.Cmd { return openRemote(u) }}))
	return nil
}

func openEdition(u *ui, far bool) tea.Cmd {
	pick := func(bedrock bool) func() tea.Cmd {
		return func() tea.Cmd {
			u.pop()
			if bedrock { // importar es para mundos de Java
				return openForm(u, nil, "", true, far)
			}
			return openWorld(u, far)
		}
	}
	u.push(newDialog(u, idioma.T("Crear servidor"), idioma.T(core.EditionAsk),
		item{label: "Java", value: idioma.T(core.JavaEdition), enter: pick(false)},
		item{label: "Bedrock", value: idioma.T(core.BedrockEdition), enter: pick(true)}))
	return nil
}

func openWorld(u *ui, far bool) tea.Cmd {
	u.push(newDialog(u, idioma.T("Crear servidor"), idioma.T("¿Con qué mundo quieres empezar?"),
		item{label: idioma.T("Mundo nuevo"), value: idioma.T("empezar de cero"), enter: func() tea.Cmd {
			u.pop()
			return openForm(u, nil, "", false, far)
		}},
		item{label: idioma.T("Importar mi mundo"), value: idioma.T("una carpeta o un .zip, también desde una USB"), enter: func() tea.Cmd {
			depth := len(u.stack) - 1
			return openBrowser(u, func(w *world.World) tea.Cmd {
				if !w.HasOwner {
					u.popTo(depth)
					return openForm(u, w, "", false, far)
				}
				var p *prompt
				p = newPrompt(u, idioma.T("Tu jugador"), idioma.T(core.OwnerQuestion), "", func(name string) (tea.Cmd, error) {
					if name != "" {
						if err := core.CheckPlayerName(name); err != nil {
							return nil, err
						}
					}
					p.onClose = nil // el mundo pasa al formulario
					u.popTo(depth)
					return openForm(u, w, name, false, far), nil
				})
				p.onClose = func() { w.Close() }
				u.push(p)
				return nil
			})
		}}))
	return nil
}

func openForm(u *ui, w *world.World, owner string, bedrock, far bool) tea.Cmd {
	c := &create{u: u, prov: provider.All()[0], bedrock: bedrock, set: core.DefaultSettings(), world: w, owner: owner}
	_, c.set.RAMMB = sysinfo.ServerRAM(sysinfo.MemoryMB())
	c.set.Port = u.app.FreePort()
	if w != nil {
		c.set = c.set.ForWorld(w)
	}
	if bedrock {
		c.edition(false)
	}
	c.set.Remote = far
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

func (c *create) title() string { return idioma.T("Crear servidor") }
func (c *create) help() []hint  { return menuHelp }
func (c *create) loading() bool { return c.versions() == nil && c.err == nil }

func (c *create) versions() []provider.Version { return c.u.versions[c.prov.ID()] }

// setType cambia el tipo de servidor y conserva la version si tambien la tiene.
func (c *create) setType(p provider.Provider) tea.Cmd {
	c.prov, c.err, c.only = p, nil, ""
	_, c.set.Fly = provider.AddonKindIn(p.ID(), "mods")
	var only tea.Cmd
	if c.cross() {
		only = loadOnly(p)
	}
	if c.versions() == nil {
		return tea.Batch(loadVersions(p), only)
	}
	c.checkVersion()
	return only
}

// cross: un servidor con mods en el que tambien entran los de Bedrock.
func (c *create) cross() bool { return c.set.Bedrock && provider.BedrockMods(c.prov.ID()) }

var bedrockModVersion = provider.BedrockModVersion // las pruebas lo sustituyen

type onlyMsg struct {
	prov, version string
	err           error
}

func loadOnly(p provider.Provider) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		v, err := bedrockModVersion(ctx, p.ID())
		return onlyMsg{p.ID(), v, err}
	}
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
	case c.cross():
		return c.only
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
		version = idioma.T("sin conexión: pulsa Enter para reintentar")
	case version == "":
		version = idioma.T("buscando…")
	case c.cross():
		version += idioma.T(" (la única con mods y Bedrock)")
	case c.world != nil && version == provider.Match(c.versions(), c.world.Version):
		version += idioma.T(" (la de tu mundo, recomendada)")
	case c.version == "":
		version = idioma.T("última (") + version + ")"
		if all := c.versions(); len(all) > 0 && provider.Latest(all) != provider.Newest(all) {
			version = provider.Latest(all) + idioma.T(" (recomendada)")
		}
	}
	items := []item{
		{key: "go", icon: c.u.th.Accent.Render("✓"), label: idioma.T("Crear e iniciar"), enter: func() tea.Cmd { c.wait = false; return c.confirm() }},
		{key: "later", icon: c.u.th.Accent.Render("+"), label: idioma.T("Crear sin iniciar"), value: idioma.T("para poner antes plugins, mods o tu mensaje"), enter: func() tea.Cmd { c.wait = true; return c.confirm() }},
		{key: "name", label: idioma.T("Nombre"), value: c.set.Name, gap: true, enter: func() tea.Cmd {
			editName(c.u, &c.set)
			return nil
		}},
		{key: "version", label: idioma.T("Versión"), value: version, enter: func() tea.Cmd {
			if c.cross() && c.only != "" {
				return c.u.notify(idioma.T("Con mods, los de Bedrock solo pueden entrar en la ")+c.only, false)
			}
			if c.cross() {
				return c.setType(c.prov)
			}
			c.err = nil
			return openVersions(c.u, c.prov, c.chosen(), false, func(id string) tea.Cmd { c.version = id; return nil })
		}},
	}
	if c.set.Remote {
		items = append(items, item{key: "far", label: idioma.T("Lista"), value: idioma.T("solo entra quien tú agregues"), enter: func() tea.Cmd { return c.u.notify(idioma.T(core.FarAdded), false) }})
	}
	if c.bedrock {
		items = append(items, item{key: "also", label: idioma.T("¿Entran los de Java?"), value: yesNo(c.set.Bedrock) + idioma.T(" (se elige ahora, después no cambia)"), enter: func() tea.Cmd {
			if why := provider.BedrockSystem(); why != "" {
				return c.u.notify(why+idioma.T(": entran los dos"), false)
			}
			c.edition(!c.set.Bedrock)
			if c.versions() == nil {
				return loadVersions(c.prov)
			}
			return nil
		}})
	} else {
		items = append(items, item{key: "also", label: idioma.T("¿Entran los de Bedrock?"), value: yesNo(c.set.Bedrock) + idioma.T(" (celular, tablet, Windows)"), enter: func() tea.Cmd {
			c.set.Bedrock = !c.set.Bedrock
			if !c.set.Bedrock {
				return nil
			}
			next := c.prov
			if !provider.BedrockMods(next.ID()) {
				next, _ = provider.Get("paper")
			}
			return tea.Batch(c.setType(next), c.u.notify(idioma.T(core.BothMods), false))
		}})
	}
	if c.pure() {
		items = slices.DeleteFunc(items, func(i item) bool { return i.key == "version" }) // siempre la ultima
	} else {
		items = append(items, item{key: "type", label: idioma.T("Tipo"), value: c.prov.Name() + ": " + c.prov.About(), enter: func() tea.Cmd {
			pickType(c.u, c.prov.ID(), c.set.Bedrock, c.setType)
			return nil
		}}, nonPremiumRow(c.u, &c.set))
	}
	if c.world != nil && c.world.HasOwner {
		owner := c.owner
		if owner == "" {
			owner = idioma.T("no conservar inventario ni posición")
		}
		items = append(items, item{key: "owner", label: idioma.T("Tu jugador"), value: owner, enter: func() tea.Cmd {
			c.u.push(newPrompt(c.u, idioma.T("Tu jugador"), idioma.T(core.OwnerQuestion), c.owner, func(name string) (tea.Cmd, error) {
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
		item{key: "more", label: idioma.T("Más ajustes"), value: idioma.T("modo, dificultad, puerto…"), enter: func() tea.Cmd {
			s := newSettings(c.u, c.set, c.world != nil, func(s core.Settings) tea.Cmd { c.set = s; c.u.pop(); return nil })
			s.creating, s.pure = true, c.pure()
			c.u.push(s)
			return nil
		}})
}

func (c *create) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(onlyMsg); ok {
		if m.prov != c.prov.ID() || !c.cross() {
			return nil
		}
		if c.only, c.err = m.version, m.err; m.err != nil {
			return c.u.fail(m.err)
		}
		return nil
	}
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

// pickType elige el tipo, agrupados por lo que se quiere hacer.
func pickType(u *ui, current string, bedrock bool, pick func(provider.Provider) tea.Cmd) {
	var items []item
	text := idioma.T(core.TypesText)
	if bedrock {
		text = idioma.T("Con los de Bedrock dentro solo se puede usar Paper, Fabric o NeoForge. ") + idioma.T(core.BedrockModsHelp)
	}
	for _, p := range provider.All() {
		if bedrock && p.ID() != "paper" && !provider.BedrockMods(p.ID()) {
			continue
		}
		style := provider.StyleOf(p.ID())
		about := style.Name + ". " + p.About()
		if style.Types[0] == p.ID() && len(style.Types) > 1 {
			about = style.Name + idioma.T(", recomendado. ") + p.About()
		}
		it := item{key: p.ID(), label: p.Name(), value: about, enter: func() tea.Cmd { u.pop(); return pick(p) }}
		if p.ID() == current {
			it.icon = u.th.Accent.Render("●")
		}
		items = append(items, it)
	}
	d := newDialog(u, idioma.T("Tipo de servidor"), text, items...)
	d.menu.selectKey(current)
	u.push(d)
}

func orUnknown(v string) string {
	if v == "" {
		return idioma.T("versión desconocida")
	}
	return printable(v)
}

func (c *create) view(w, h int) string {
	c.menu.set(c.rows())
	head := idioma.T("Ya está todo listo. Cambia solo lo que quieras.")
	var notes []string
	if c.pure() {
		head = idioma.T(core.BedrockPure)
		if v := c.chosen(); v != "" {
			head += idioma.T(" Versión ") + v + "."
		} else if c.err != nil {
			head += idioma.T(" Sin conexión: pulsa Crear para reintentar.")
		}
		notes = append(notes, idioma.T(core.BedrockAccounts)+".", idioma.T(core.BedrockBeta))
	}
	for _, r := range c.risks() {
		notes = append(notes, "▲ "+r)
	}
	if !c.pure() {
		if c.cross() {
			notes = append(notes, "▲ "+idioma.T(core.BedrockModsHelp))
		} else {
			notes = append(notes, provider.StyleOf(c.prov.ID()).World)
		}
	}
	if c.world == nil {
		for _, r := range core.VersionRisks(c.versions(), c.prov.Name(), c.chosen()) {
			notes = append(notes, "▲ "+r)
		}
	}
	if c.world != nil {
		head = fmt.Sprintf(idioma.T("Mundo: %s · %s · %s"), printable(c.world.Name), orUnknown(c.world.Version), core.Size(c.world.Size))
		if v := c.chosen(); v != "" && len(notes) == 0 && v != provider.Match(c.versions(), c.world.Version) {
			notes = append(notes, idioma.T("La copia del mundo se actualizará a la ")+v+idioma.T(". El original no se toca."))
		}
		if !c.world.HasOwner {
			notes = append(notes, idioma.T("Este mundo no trae datos de un dueño. Los jugadores que ya tuviera se conservan."))
		}
	}
	if c.set.NonPremium {
		notes = append(notes, "▲ "+idioma.T(core.NonPremiumWarning))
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
			return c.setType(c.prov)
		}
		return c.u.notify(idioma.T("Espera un momento: se están buscando las versiones"), false)
	}
	if why := core.BedrockReason(c.prov.ID(), c.chosen()); c.set.Bedrock && why != "" {
		return c.u.notify("Bedrock "+why, true)
	}
	risks := c.risks()
	if len(risks) == 0 {
		return c.askEULA()
	}
	c.u.push(newDialog(c.u, idioma.T("Antes de seguir"), "▲ "+strings.Join(risks, "\n\n▲ ")+idioma.T("\n\nTu mundo original no se toca en ningún caso."),
		item{label: idioma.T("Volver"), enter: func() tea.Cmd { c.u.pop(); return nil }},
		item{label: idioma.T("Seguir de todos modos"), enter: func() tea.Cmd { c.u.pop(); return c.askEULA() }}))
	return nil
}

func (c *create) askEULA() tea.Cmd {
	c.u.push(newDialog(c.u, "EULA",
		idioma.T("Minecraft exige aceptar su acuerdo de licencia (EULA). Léelo aquí:\n\n")+config.EULAURL,
		item{label: idioma.T("No acepto, volver"), enter: func() tea.Cmd { c.u.pop(); return nil }},
		item{label: idioma.T("La he leído y la acepto"), enter: func() tea.Cmd {
			c.u.pop()
			o := core.CreateOptions{Settings: c.set, Provider: c.prov.ID(), Version: c.chosen(), AcceptEULA: true}
			if c.world != nil {
				return startImport(c, o)
			}
			srv, err := c.u.app.Create(o)
			if err != nil {
				return c.u.fail(err)
			}
			return c.u.created(srv, c.wait)
		}}))
	return nil
}

// created abre el servidor recien creado y lo inicia.
func (u *ui) created(srv *core.Server, wait bool) tea.Cmd {
	u.popTo(1)
	s := newServerScreen(u, srv)
	u.push(s)
	if wait {
		return u.notify(idioma.T("Servidor creado. Revísalo y elige Iniciar cuando quieras."), false)
	}
	return s.start()
}

// importing muestra la copia de un mundo.
type importing struct {
	u           *ui
	cancel      context.CancelFunc
	done, total int64
	canceled    bool
	wait        bool // no iniciarlo despues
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
	s := &importing{u: c.u, wait: c.wait, cancel: cancel, total: c.world.Size}
	c.u.push(s)
	w, owner, app, send := c.world, c.owner, c.u.app, c.u.send
	return func() tea.Msg {
		defer cancel()
		srv, err := app.CreateFromWorld(ctx, o, w, owner, func(done, total int64) { send(copyMsg{s, done, total}) })
		return importedMsg{s, srv, err}
	}
}

func (s *importing) title() string { return idioma.T("Importando") }
func (s *importing) loading() bool { return true }
func (s *importing) help() []hint  { return []hint{{"Esc", idioma.T("cancelar")}} }
func (s *importing) back() bool    { s.canceled = true; s.cancel(); return true }

func (s *importing) update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case copyMsg:
		s.done, s.total = m.done, m.total
	case importedMsg:
		switch {
		case errors.Is(m.err, context.Canceled):
			s.u.pop()
			return s.u.notify(idioma.T("Importación cancelada. No quedó nada a medias."), false)
		case m.err != nil:
			s.u.pop()
			return s.u.fail(m.err)
		}
		return s.u.created(m.srv, s.wait)
	}
	return nil
}

func (s *importing) view(w, h int) string {
	if s.canceled {
		return s.u.spin() + idioma.T(" Cancelando…")
	}
	out := s.u.spin() + idioma.T(" Copiando tu mundo. El original no se modifica.")
	if s.total > 0 {
		out += "\n\n" + s.u.bar(min(s.done, s.total), s.total, min(w, 76)) + "\n" +
			s.u.th.Dim.Render(core.Size(s.done)+idioma.T(" de ")+core.Size(s.total))
	}
	return out
}
