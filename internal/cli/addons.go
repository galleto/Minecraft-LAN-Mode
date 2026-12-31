package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

var searchAddons = provider.SearchAddons // las pruebas lo sustituyen

// addonsScreen instala, apaga y quita los plugins o mods de un servidor.
type addonsScreen struct {
	u    *ui
	srv  *core.Server
	menu menu
	list []core.Addon
	seen string // estado para el que se leyo la lista
}

// kind es la clase principal; Arclight tiene dos.
func (a *addonsScreen) kind() provider.AddonKind {
	if k := a.srv.AddonKinds(); len(k) > 0 {
		return k[0]
	}
	return provider.AddonKind{}
}

func (a *addonsScreen) title() string { return idioma.T("Plugins y mods") }
func (a *addonsScreen) help() []hint  { return menuHelp }

func (a *addonsScreen) read() {
	v := a.srv.Snapshot()
	if key := fmt.Sprint(v.State, v.Message); key != a.seen && v.State != core.Working {
		a.seen, a.list = key, a.srv.Addons()
	}
}

func (a *addonsScreen) rows() []item {
	a.read()
	back := item{key: "back", label: idioma.T("Volver"), gap: true, enter: func() tea.Cmd { a.u.pop(); return nil }}
	if a.srv.Snapshot().State == core.Working {
		return []item{{key: "stop", icon: a.u.th.Red.Render("✗"), label: idioma.T("Cancelar"), enter: func() tea.Cmd { return a.done("", a.srv.Stop()) }}, back}
	}
	name := a.kind().Name
	items := []item{
		{key: "file", icon: a.u.th.Accent.Render("+"), label: idioma.T("Añadir un archivo .jar"), value: idioma.T("que ya tengas"), enter: func() tea.Cmd {
			ask := newPrompt(a.u, idioma.T("Añadir un ")+name, idioma.T("Pega la ruta del archivo .jar:"), "", func(p string) (tea.Cmd, error) {
				title, err := a.srv.AddFile(strings.Trim(p, `"'`))
				a.seen = ""
				if err != nil {
					return nil, err
				}
				return a.u.notify(title+idioma.T(" está añadido"), false), nil
			})
			ask.input.CharLimit = 1000
			a.u.push(ask)
			return nil
		}},
	}
	for i, k := range a.srv.AddonKinds() {
		items = slices.Insert(items, i, item{key: "search" + k.Dir, icon: a.u.th.Accent.Render("+"), label: idioma.T("Buscar ") + k.Many, value: idioma.T("en Modrinth, con un Enter"), enter: func() tea.Cmd { return a.ask(k) }})
	}
	if f, ok := a.srv.FriendMods(); ok {
		items = append(items, item{key: "friends", label: idioma.T("Lo que necesitan tus amigos"), value: idioma.T("junta los mods en un archivo"), enter: func() tea.Cmd { a.friends(f); return nil }})
	}
	known := false
	for i, x := range a.list {
		known = known || x.ID != ""
		value := printable(x.Version)
		switch {
		case !x.On:
			value += idioma.T("  apagado")
		case x.Bedrock:
			value += idioma.T("  para los de Bedrock")
		case x.ForEveryone:
			value += idioma.T("  tus amigos también lo necesitan")
		}
		items = append(items, item{key: x.File, label: printable(x.Title), value: strings.TrimSpace(value), gap: i == 0,
			enter: func() tea.Cmd { a.actions(x); return nil }})
	}
	if known {
		items = append(items, item{key: "update", label: idioma.T("Actualizar todos"), gap: true, enter: func() tea.Cmd { return a.done("", a.srv.UpdateAddons()) }})
	}
	return append(items, back)
}

func (a *addonsScreen) friends(f core.FriendMods) {
	text := printable(f.Text()) + "\n\n" + idioma.T(core.FriendsMissing)
	var items []item
	if f.Pack != nil {
		text += idioma.T("\n\nEl modpack: https://modrinth.com/project/") + printable(f.Pack.ID)
	}
	if len(f.Mods) > 0 {
		items = append(items, item{label: idioma.T("Crear archivo con los mods"), enter: func() tea.Cmd {
			dir, err := a.srv.ExportFriendMods()
			if err != nil {
				return a.u.fail(err)
			}
			a.u.pop()
			a.u.push(newDialog(a.u, idioma.T("Mods para tus amigos"), idioma.T("Están en:\n")+printable(dir)+idioma.T("\n\nEl .mrpack se importa en Prism Launcher o Modrinth App e instala todo. El .zip sirve para cualquier launcher y trae los pasos."),
				item{label: idioma.T("Volver"), enter: func() tea.Cmd { a.u.pop(); return nil }}))
			return nil
		}})
	}
	a.u.push(newDialog(a.u, idioma.T("Lo que necesitan tus amigos"), text, append(items, item{label: idioma.T("Volver"), enter: func() tea.Cmd { a.u.pop(); return nil }})...))
}

func (a *addonsScreen) done(text string, err error) tea.Cmd {
	a.seen = ""
	if err != nil {
		return a.u.fail(err)
	}
	if text != "" {
		return a.u.notify(text, false)
	}
	return nil
}

func (a *addonsScreen) actions(x core.Addon) {
	if x.Bedrock {
		a.u.push(newDialog(a.u, printable(x.Title), idioma.T("Lo pone y lo actualiza la app para que entren los de Bedrock. Para quitarlo, desactiva su entrada en Ajustes."),
			item{label: idioma.T("Volver"), enter: func() tea.Cmd { a.u.pop(); return nil }}))
		return
	}
	turn := idioma.T("Apagar sin borrarlo")
	if !x.On {
		turn = idioma.T("Encender")
	}
	a.u.push(newDialog(a.u, printable(x.Title), idioma.T("Está en ")+printable(x.File),
		item{label: turn, enter: func() tea.Cmd { a.u.pop(); return a.done("", a.srv.SwitchAddon(x, !x.On)) }},
		item{label: idioma.T("Quitar"), enter: func() tea.Cmd {
			a.u.pop()
			a.u.push(newDialog(a.u, idioma.T("Quitar ")+printable(x.Title), a.srv.RemoveAddonText(x),
				item{label: idioma.T("Cancelar"), enter: func() tea.Cmd { a.u.pop(); return nil }},
				item{label: idioma.T("Quitar"), enter: func() tea.Cmd { a.u.pop(); return a.done("", a.srv.RemoveAddon(x)) }}))
			return nil
		}},
		item{label: idioma.T("Volver"), enter: func() tea.Cmd { a.u.pop(); return nil }}))
}

func (a *addonsScreen) update(msg tea.Msg) tea.Cmd {
	a.menu.set(a.rows())
	return a.menu.update(msg)
}

func (a *addonsScreen) view(w, h int) string {
	a.menu.set(a.rows())
	v := a.srv.Snapshot()
	head := idioma.T(core.AddonWarning)
	switch {
	case v.State == core.Working:
		head = a.u.spin() + " " + v.Message + "…"
		if v.Total > 0 {
			head += fmt.Sprintf(" %d %%", v.Done*100/v.Total)
		}
	case v.Err != nil:
		head = a.u.th.Red.Render(wrap("✗ "+v.Err.Error(), w))
	case v.Message != "":
		head = v.Message
	case len(a.list) == 0:
		head = idioma.T("Todavía no hay ") + a.kind().Many + ". " + head
	}
	head = wrap(head, w)
	return head + "\n\n" + a.menu.view(a.u, w, h-height(head)-1)
}

func (a *addonsScreen) ask(k provider.AddonKind) tea.Cmd {
	a.u.push(newPrompt(a.u, idioma.T("Buscar"), idioma.T("¿Qué ")+k.Name+idioma.T(" buscas? Vacío enseña los más descargados."), "", func(q string) (tea.Cmd, error) {
		a.u.pop()
		return a.search(k.Dir, q), nil
	}))
	return nil
}

// foundScreen son los resultados de una busqueda.
type foundScreen struct {
	a      *addonsScreen
	dir    string
	list   []provider.Addon
	err    error
	ready  bool
	menu   menu
	cancel context.CancelFunc
}

type foundMsg struct {
	f    *foundScreen
	list []provider.Addon
	err  error
}

func (a *addonsScreen) search(dir, q string) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	f := &foundScreen{a: a, dir: dir, cancel: cancel}
	a.u.push(f)
	v := a.srv.Snapshot()
	set, _ := a.srv.Settings()
	return func() tea.Msg {
		l, err := searchAddons(ctx, v.Provider, v.Version, provider.Query{Dir: dir, Text: q, ServerOnly: dir == "mods" && set.Bedrock})
		return foundMsg{f, l, err}
	}
}

func (f *foundScreen) title() string { return idioma.T("Resultados") }
func (f *foundScreen) help() []hint  { return menuHelp }
func (f *foundScreen) loading() bool { return !f.ready }
func (f *foundScreen) close()        { f.cancel() }

func (f *foundScreen) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(foundMsg); ok {
		if m.f == f {
			f.ready, f.list, f.err = true, m.list, m.err
			f.menu.set(f.rows())
		}
		return nil
	}
	return f.menu.update(msg)
}

func (f *foundScreen) rows() []item {
	u := f.a.u
	var items []item
	for _, x := range f.list {
		title := printable(x.Title)
		text := printable(x.About) + idioma.T("\n\nDe ") + printable(x.Author) + idioma.T(", con ") + core.Count(x.Downloads) + idioma.T(" descargas.\nmodrinth.com/project/") + printable(x.ID)
		if x.ForEveryone() {
			text += idioma.T("\n\n▲ Tus amigos también tienen que instalarlo en su Minecraft.")
		}
		items = append(items, item{key: x.ID, label: title, value: printable(x.About), enter: func() tea.Cmd {
			u.push(newDialog(u, title, text,
				item{label: idioma.T("Instalar"), enter: func() tea.Cmd {
					u.popTo(len(u.stack) - 2) // vuelve a la lista, donde se ve el progreso
					return f.a.done("", f.a.srv.InstallAddon(core.Wanted{ID: x.ID, Title: title, Dir: f.dir}))
				}},
				item{label: idioma.T("Volver"), enter: func() tea.Cmd { u.pop(); return nil }}))
			return nil
		}})
	}
	return append(items, item{key: "back", label: idioma.T("Volver"), gap: true, enter: func() tea.Cmd { u.pop(); return nil }})
}

func (f *foundScreen) view(w, h int) string {
	v := f.a.srv.Snapshot()
	head := idioma.T("Con versión para tu ") + providerName(v.Provider) + " " + v.Version + ":"
	switch {
	case !f.ready:
		return f.a.u.spin() + idioma.T(" Buscando…")
	case f.err != nil:
		head = f.a.u.th.Red.Render(wrap(idioma.T("✗ No se pudo buscar: ")+f.err.Error(), w))
	case len(f.list) == 0:
		head = idioma.T("No hay resultados para la ") + v.Version + idioma.T(". Prueba con otra palabra, mejor en inglés.")
	}
	head = wrap(head, w)
	return head + "\n\n" + f.menu.view(f.a.u, w, h-height(head)-1)
}
