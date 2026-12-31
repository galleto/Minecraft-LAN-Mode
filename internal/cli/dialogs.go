package cli

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// dialog explica algo y ofrece unas pocas opciones.
type dialog struct {
	u          *ui
	name, text string
	menu       menu
}

func newDialog(u *ui, name, text string, items ...item) *dialog {
	return &dialog{u: u, name: name, text: text, menu: menu{items: items}}
}

func (d *dialog) title() string              { return d.name }
func (d *dialog) update(msg tea.Msg) tea.Cmd { return d.menu.update(msg) }
func (d *dialog) help() []hint               { return menuHelp }

func (d *dialog) view(w, h int) string {
	// En ventanas pequeñas se recorta el texto, nunca las opciones.
	lines := strings.Split(lipgloss.Wrap(d.text, min(w, 76), ""), "\n")
	if room := max(1, h-1-min(len(d.menu.items), 4)); len(lines) > room {
		lines = append(lines[:room-1:room-1], idioma.T("… (agranda la ventana para leerlo todo)"))
	}
	return strings.Join(lines, "\n") + "\n\n" + d.menu.view(d.u, w, h-len(lines)-1)
}

// prompt pide un texto. done devuelve un error para seguir en la pantalla.
type prompt struct {
	u              *ui
	name, question string
	input          textinput.Model
	err            error
	done           func(string) (tea.Cmd, error)
	onClose        func() // al salir sin terminar
}

func (p *prompt) close() {
	if p.onClose != nil {
		p.onClose()
	}
}

func newPrompt(u *ui, name, question, value string, done func(string) (tea.Cmd, error)) *prompt {
	p := &prompt{u: u, name: name, question: question, input: u.newInput(""), done: done}
	p.input.SetValue(value)
	p.input.CharLimit = 100
	return p
}

func (p *prompt) title() string { return p.name }
func (p *prompt) help() []hint {
	return []hint{{"Enter", idioma.T("aceptar")}, {"Esc", idioma.T("cancelar")}}
}

func (p *prompt) update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "enter" {
		n := len(p.u.stack)
		cmd, err := p.done(strings.TrimSpace(p.input.Value()))
		if p.err = err; err == nil && len(p.u.stack) == n && p.u.top() == screen(p) {
			p.u.pop()
		}
		return cmd
	}
	p.err = nil
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return cmd
}

func (p *prompt) view(w, h int) string {
	p.input.SetWidth(min(w, 60) - 8)
	out := lipgloss.Wrap(p.question, w, "") + "\n\n" + p.u.box(p.input.View(), p.u.th.Accent, min(w, 60))
	if p.err != nil {
		out += "\n" + p.u.th.Red.Render(lipgloss.Wrap("✗ "+p.err.Error(), w, ""))
	}
	return out
}

// newPicker elige uno de varios valores.
func newPicker(u *ui, name string, opts []core.Option, current string, pick func(string)) *dialog {
	d := &dialog{u: u, name: name, text: idioma.T("Elige una opción:")}
	for _, o := range opts {
		it := item{key: o.Value, label: idioma.T(o.Label), enter: func() tea.Cmd { u.pop(); pick(o.Value); return nil }}
		if o.Value == current {
			it.value = idioma.T("actual")
		}
		d.menu.items = append(d.menu.items, it)
	}
	d.menu.selectKey(current)
	return d
}
