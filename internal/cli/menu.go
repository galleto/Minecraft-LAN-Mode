package cli

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// item es una fila de menu. Con step, las flechas izquierda y derecha cambian su valor.
type item struct {
	key   string // identifica la fila cuando la lista se reconstruye
	icon  string // ya con color; vacio si no lleva
	label string
	value string
	enter func() tea.Cmd
	step  func(dir int)
	gap   bool // deja una linea en blanco antes
}

// menu es una lista que se maneja con flechas y Enter. Si search no es nil,
// escribir filtra.
type menu struct {
	items   []item
	cursor  int
	search  func(query string) []item
	input   textinput.Model
	results []item
}

func newSearch(u *ui, placeholder string, search func(string) []item) menu {
	m := menu{search: search, input: u.newInput(placeholder)}
	m.input.Prompt = ""
	return m
}

func (m *menu) query() string {
	if m.search == nil {
		return ""
	}
	return strings.TrimSpace(m.input.Value())
}

func (m *menu) shown() []item {
	if m.query() != "" {
		return m.results
	}
	return m.items
}

// set cambia las filas sin mover la seleccion de sitio.
func (m *menu) set(items []item) {
	key := ""
	if m.query() == "" && m.cursor < len(m.items) {
		key = m.items[m.cursor].key
	}
	m.items = items
	if m.query() != "" {
		return
	}
	for i, it := range items {
		if it.key == key {
			m.cursor = i
			return
		}
	}
	m.cursor = min(m.cursor, max(0, len(items)-1))
}

func (m *menu) selectKey(key string) {
	for i, it := range m.items {
		if it.key == key {
			m.cursor = i
		}
	}
}

// back borra la busqueda; devuelve false si no habia nada que borrar.
func (m *menu) back() bool {
	if m.search == nil || m.input.Value() == "" {
		return false
	}
	m.input.Reset()
	m.cursor = 0
	return true
}

func (m *menu) update(msg tea.Msg) tea.Cmd {
	list := m.shown()
	if k, ok := msg.(tea.KeyPressMsg); ok {
		n := len(list)
		switch k.String() {
		case "up", "shift+tab":
			m.cursor = (m.cursor - 1 + n) % max(1, n)
			return nil
		case "down", "tab":
			m.cursor = (m.cursor + 1) % max(1, n)
			return nil
		case "pgup":
			m.cursor = max(0, m.cursor-10)
			return nil
		case "pgdown":
			m.cursor = max(0, min(n-1, m.cursor+10))
			return nil
		case "home":
			m.cursor = 0
			return nil
		case "end":
			m.cursor = max(0, n-1)
			return nil
		case "enter":
			if m.cursor < n && list[m.cursor].enter != nil {
				return list[m.cursor].enter()
			}
			return nil
		case "left", "right":
			if m.cursor < n && list[m.cursor].step != nil {
				list[m.cursor].step(map[string]int{"left": -1, "right": 1}[k.String()])
				return nil
			}
		}
	}
	if m.search == nil {
		return nil
	}
	old := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != old {
		m.cursor = 0
		if q := m.query(); q != "" {
			m.results = m.search(q)
		}
	}
	return cmd
}

func (m *menu) view(u *ui, w, h int) string {
	var head []string
	if m.search != nil {
		head = append(head, u.th.Dim.Render(idioma.T("Buscar: "))+m.input.View(), "")
	}
	list := m.shown()
	if len(list) == 0 && m.query() != "" {
		return strings.Join(append(head, u.th.Dim.Render(idioma.T("No hay resultados con «")+m.query()+idioma.T("». Esc borra la búsqueda."))), "\n")
	}

	labelW := 0
	for _, it := range list {
		if it.value != "" {
			labelW = max(labelW, lipgloss.Width(it.label))
		}
	}
	labelW = min(labelW, w/2)
	var lines []string
	selected := 0
	for i, it := range list {
		if it.gap && i > 0 {
			lines = append(lines, "")
		}
		pointer, label := "  ", it.label
		if it.value != "" {
			label += strings.Repeat(" ", max(0, labelW-lipgloss.Width(label)))
		}
		value := it.value
		if i == m.cursor {
			selected = len(lines)
			pointer, label = u.th.Selected.Render("❯ "), u.th.Selected.Render(label)
			if it.step != nil {
				value = "← " + value + " →"
			}
		} else if value != "" {
			value = u.th.Dim.Render(value)
		}
		line := pointer
		if it.icon != "" {
			line += it.icon + " "
		}
		line += label
		if value != "" {
			line += "   " + value
		}
		lines = append(lines, ansi.Truncate(line, w, "…"))
	}
	return strings.Join(append(head, window(u, lines, selected, h-len(head))...), "\n")
}

// window recorta las filas alrededor de la seleccion e indica cuantas quedan fuera.
func window(u *ui, lines []string, selected, h int) []string {
	if len(lines) <= h {
		return lines
	}
	if h < 3 { // sin sitio para los avisos: al menos se ve la seleccion
		return lines[selected:min(len(lines), selected+max(1, h))]
	}
	h -= 2
	from := min(max(0, selected-h/2), len(lines)-h)
	above, below := "", ""
	if from > 0 {
		above = u.th.Dim.Render(fmt.Sprintf(idioma.T("  ↑ %d más"), from))
	}
	if rest := len(lines) - from - h; rest > 0 {
		below = u.th.Dim.Render(fmt.Sprintf(idioma.T("  ↓ %d más"), rest))
	}
	if above == "" {
		return append(append([]string{}, lines[:h+1]...), u.th.Dim.Render(fmt.Sprintf(idioma.T("  ↓ %d más"), len(lines)-h-1)))
	}
	return append(append([]string{above}, lines[from:from+h]...), below)
}
