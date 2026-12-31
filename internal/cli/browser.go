package cli

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// browser elige la carpeta o el .zip de un mundo con las flechas, o pegando la ruta.
type browser struct {
	u    *ui
	menu menu
	dirs []string // carpetas abiertas; vacio en la lista de sitios
	busy string   // que esta haciendo
	done func(*world.World) tea.Cmd
}

type (
	placesMsg struct {
		b      *browser
		places []world.Place
		err    error
	}
	worldMsg struct {
		b   *browser
		w   *world.World
		err error
	}
)

func openBrowser(u *ui, done func(*world.World) tea.Cmd) tea.Cmd {
	b := &browser{u: u, done: done}
	u.push(b)
	return b.load()
}

func (b *browser) title() string { return idioma.T("Importar mi mundo") }
func (b *browser) loading() bool { return b.busy != "" }

func (b *browser) help() []hint {
	return []hint{{"↑↓", idioma.T("moverse")}, {"Enter", idioma.T("abrir o elegir")}, {idioma.T("Escribe"), idioma.T("para buscar")}, {idioma.T("Pega"), idioma.T("una ruta")}, {"Esc", idioma.T("volver")}}
}

func (b *browser) back() bool {
	if b.menu.back() {
		return true
	}
	if len(b.dirs) == 0 {
		return false
	}
	from := b.dirs[len(b.dirs)-1]
	b.dirs = b.dirs[:len(b.dirs)-1]
	b.show(b.read())
	b.menu.selectKey(from)
	return true
}

func (b *browser) dir() string {
	if len(b.dirs) == 0 {
		return ""
	}
	return b.dirs[len(b.dirs)-1]
}

// load lee la carpeta sin bloquear la pantalla: una USB puede tardar.
func (b *browser) load() tea.Cmd {
	b.busy = idioma.T("Leyendo la carpeta")
	return func() tea.Msg { p, err := b.read(); return placesMsg{b, p, err} }
}

func (b *browser) read() ([]world.Place, error) {
	if b.dir() == "" {
		return world.Places(world.Place{Path: b.u.app.BackupsDir(), Label: idioma.T("Copias de esta app")}), nil
	}
	return world.List(b.dir())
}

func (b *browser) show(places []world.Place, err error) tea.Cmd {
	b.busy = ""
	if err != nil {
		if len(b.dirs) > 0 {
			b.dirs = b.dirs[:len(b.dirs)-1]
		}
		return b.u.notify(idioma.T("No se puede abrir esa carpeta: ")+err.Error(), true)
	}
	items := make([]item, 0, len(places)+1)
	for _, p := range places {
		it := item{key: p.Path, icon: b.u.th.Dim.Render("›"), label: printable(p.Label), value: idioma.T(p.Kind), enter: func() tea.Cmd {
			if p.Kind == world.KindWorld || p.Kind == world.KindZip {
				return b.open(p.Path)
			}
			b.dirs = append(b.dirs, p.Path)
			return b.load()
		}}
		if p.Kind == world.KindWorld || p.Kind == world.KindZip {
			it.icon = b.u.th.Accent.Render("●")
		}
		items = append(items, it)
	}
	if b.dir() == "" {
		items = append(items, item{key: "path", icon: b.u.th.Accent.Render("+"), label: idioma.T("Escribir o pegar la ruta"), gap: true, enter: b.ask})
	}
	b.menu = newSearch(b.u, idioma.T("escribe parte del nombre"), func(q string) []item {
		var out []item
		for _, it := range items {
			if strings.Contains(strings.ToLower(it.label), strings.ToLower(q)) {
				out = append(out, it)
			}
		}
		return out
	})
	b.menu.items = items
	return nil
}

func (b *browser) ask() tea.Cmd {
	b.u.push(newPrompt(b.u, idioma.T("Ruta"), idioma.T("Pega la ruta de la carpeta del mundo o de su .zip:"), "", func(p string) (tea.Cmd, error) {
		b.u.pop()
		return b.open(p), nil
	}))
	return nil
}

func (b *browser) open(path string) tea.Cmd {
	b.busy = idioma.T("Comprobando el mundo")
	return func() tea.Msg { w, err := world.Open(path); return worldMsg{b, w, err} }
}

func (b *browser) update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case placesMsg:
		if m.b == b {
			return b.show(m.places, m.err)
		}
		return nil
	case tea.PasteMsg:
		if strings.ContainsAny(m.Content, `/\`) && b.busy == "" {
			return b.open(m.Content)
		}
	}
	if b.busy != "" {
		return nil
	}
	return b.menu.update(msg)
}

func (b *browser) view(w, h int) string {
	if b.busy != "" {
		return b.u.spin() + " " + b.busy + "…"
	}
	head := idioma.T("¿Dónde está tu mundo? El original no se modifica: se copia.")
	if d := b.dir(); d != "" {
		head = b.u.th.Dim.Render(idioma.T("En ")) + printable(d)
		if len(b.menu.items) == 0 {
			return wrap(head, w) + idioma.T("\n\nAquí no hay carpetas ni archivos .zip.")
		}
	}
	head = wrap(head, w) + "\n\n"
	return head + b.menu.view(b.u, w, h-height(head)+1)
}

// printable limpia nombres de archivo antes de mostrarlos.
func printable(s string) string { return logline.Clean(strings.ToValidUTF8(s, "?")) }
