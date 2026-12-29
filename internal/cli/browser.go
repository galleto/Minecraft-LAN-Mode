package cli

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/Minecraft-LAN-Mode/internal/world"
)

// browser elige la carpeta o el .zip de un mundo con las flechas, o pegando la ruta.
type browser struct {
	u    *ui
	menu menu
	dirs []string // carpetas abiertas; vacio en la lista de sitios
	busy string   // que esta haciendo
	done func(*world.World) tea.Cmd
}

type place struct{ path, label, kind string }

const (
	kindWorld = "mundo"
	kindZip   = "archivo .zip"
	kindDir   = "carpeta"
)

type (
	placesMsg struct {
		b      *browser
		places []place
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

func (b *browser) title() string { return "Importar mi mundo" }
func (b *browser) loading() bool { return b.busy != "" }

func (b *browser) help() []hint {
	return []hint{{"↑↓", "moverse"}, {"Enter", "abrir o elegir"}, {"Escribe", "para buscar"}, {"Pega", "una ruta"}, {"Esc", "volver"}}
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
	b.busy = "Leyendo la carpeta"
	return func() tea.Msg { p, err := b.read(); return placesMsg{b, p, err} }
}

func (b *browser) read() ([]place, error) {
	if b.dir() == "" {
		return startPlaces(), nil
	}
	return listDir(b.dir())
}

func (b *browser) show(places []place, err error) tea.Cmd {
	b.busy = ""
	if err != nil {
		if len(b.dirs) > 0 {
			b.dirs = b.dirs[:len(b.dirs)-1]
		}
		return b.u.notify("No se puede abrir esa carpeta: "+err.Error(), true)
	}
	items := make([]item, 0, len(places)+1)
	for _, p := range places {
		it := item{key: p.path, icon: b.u.th.Dim.Render("›"), label: printable(p.label), value: p.kind, enter: func() tea.Cmd {
			if p.kind == kindWorld || p.kind == kindZip {
				return b.open(p.path)
			}
			b.dirs = append(b.dirs, p.path)
			return b.load()
		}}
		if p.kind == kindWorld || p.kind == kindZip {
			it.icon = b.u.th.Accent.Render("●")
		}
		items = append(items, it)
	}
	if b.dir() == "" {
		items = append(items, item{key: "path", icon: b.u.th.Accent.Render("+"), label: "Escribir o pegar la ruta", gap: true, enter: b.ask})
	}
	b.menu = newSearch(b.u, "escribe parte del nombre", func(q string) []item {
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
	b.u.push(newPrompt(b.u, "Ruta", "Pega la ruta de la carpeta del mundo o de su .zip:", "", func(p string) (tea.Cmd, error) {
		b.u.pop()
		return b.open(p), nil
	}))
	return nil
}

func (b *browser) open(path string) tea.Cmd {
	b.busy = "Comprobando el mundo"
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
	head := "¿Dónde está tu mundo? El original no se modifica: se copia."
	if d := b.dir(); d != "" {
		head = b.u.th.Dim.Render("En ") + printable(d)
		if len(b.menu.items) == 0 {
			return wrap(head, w) + "\n\nAquí no hay carpetas ni archivos .zip."
		}
	}
	head = wrap(head, w) + "\n\n"
	return head + b.menu.view(b.u, w, h-height(head)+1)
}

// printable limpia nombres de archivo antes de mostrarlos.
func printable(s string) string { return cleanLine(strings.ToValidUTF8(s, "?")) }

func startPlaces() []place {
	var out []place
	add := func(path, label string) {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			out = append(out, place{path, label, kindDir})
		}
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		add(filepath.Join(os.Getenv("APPDATA"), ".minecraft", "saves"), "Mis mundos de Minecraft")
		for c := 'D'; c <= 'Z'; c++ {
			add(string(c)+`:\`, "Disco o USB "+string(c)+":")
		}
	case "darwin":
		add(filepath.Join(home, "Library", "Application Support", "minecraft", "saves"), "Mis mundos de Minecraft")
		vols, _ := filepath.Glob("/Volumes/*")
		for _, v := range vols {
			add(v, "Disco o USB: "+filepath.Base(v))
		}
	default:
		add(filepath.Join(home, ".minecraft", "saves"), "Mis mundos de Minecraft")
		user := filepath.Base(home)
		for _, pattern := range []string{"/run/media/" + user + "/*", "/media/" + user + "/*", "/mnt/*"} {
			vols, _ := filepath.Glob(pattern)
			for _, v := range vols {
				add(v, "Disco o USB: "+filepath.Base(v))
			}
		}
	}
	for _, d := range []string{"Downloads", "Descargas"} {
		add(filepath.Join(home, d), "Descargas")
	}
	add(home, "Carpeta personal")
	return out
}

// listDir enseña solo lo que sirve aqui: mundos, archivos .zip y carpetas.
func listDir(dir string) ([]place, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []place
	for _, e := range entries {
		name, path := e.Name(), filepath.Join(dir, e.Name())
		if strings.HasPrefix(name, ".") && name != ".minecraft" {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			st, err := os.Stat(path)
			isDir = err == nil && st.IsDir()
		}
		switch {
		case isDir && world.IsWorld(path):
			out = append(out, place{path, name, kindWorld})
		case isDir:
			out = append(out, place{path, name, kindDir})
		case strings.EqualFold(filepath.Ext(name), ".zip"):
			out = append(out, place{path, name, kindZip})
		}
	}
	order := map[string]int{kindWorld: 0, kindZip: 1, kindDir: 2}
	slices.SortStableFunc(out, func(a, b place) int {
		return cmp.Or(order[a.kind]-order[b.kind], strings.Compare(strings.ToLower(a.label), strings.ToLower(b.label)))
	})
	return out, nil
}
