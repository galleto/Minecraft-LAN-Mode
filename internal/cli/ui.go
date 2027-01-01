// Package cli es la interfaz de terminal: menus con flechas hechos con Bubble Tea.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/update"
)

const (
	shutdownTimeout = 90 * time.Second
	maxWidth        = 100
	minWidth        = 40
	minHeight       = 14
)

type Options struct {
	ASCII   bool // sin iconos ni acentos
	NoColor bool
}

// screen es una pantalla de la pila. Esc quita la de arriba.
type screen interface {
	title() string
	update(msg tea.Msg) tea.Cmd
	view(w, h int) string
	help() []hint
}

// Interfaces opcionales de las pantallas.
type (
	backer interface{ back() bool } // true si Esc ya hizo algo y no hay que salir
	loader interface{ loading() bool }
	closer interface{ close() } // al quitar la pantalla
)

type hint struct{ key, does string }

var menuHelp = []hint{{"↑↓", "moverse"}, {"Enter", "elegir"}, {"Esc", "volver"}}

type (
	refreshMsg struct{}
	tickMsg    struct{}
	clearToast struct{ id int }
	toastMsg   struct {
		text string
		bad  bool
	}
	quitDoneMsg struct{ err error }
)

type ui struct {
	app   *core.App
	send  func(tea.Msg) // para avisar desde fuera del hilo de la pantalla
	opts  Options
	th    theme
	w, h  int
	stack []screen

	versions map[string][]provider.Version // por tipo de servidor

	toast    string
	toastBad bool
	toastID  int
	frame    int
	ticking  bool
	quitting bool
	err      error

	newTag  string // version nueva que se ofrece
	release release
	bye     string // se escribe al salir
}

// Run abre la interfaz hasta que el usuario sale y despues apaga todo. release
// devuelve Ctrl+C a su efecto normal si hay que terminar de apagar fuera de ella.
func Run(ctx context.Context, release func(), app *core.App, warnings []error, o Options) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) || os.Getenv("TERM") == "dumb" {
		return errors.New(idioma.T("abre este programa en una ventana de terminal"))
	}
	o.ASCII = o.ASCII || needsASCII(os.Getenv)

	u := newUI(app, o)
	if len(warnings) > 0 {
		u.toast, u.toastBad = errors.Join(warnings...).Error(), true
	}
	popts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithoutSignalHandler()}
	if o.NoColor {
		popts = append(popts, tea.WithColorProfile(colorprofile.Ascii))
	}
	p := tea.NewProgram(u, popts...)
	u.send = p.Send

	// Los avisos del nucleo se agrupan: un registro muy rapido no satura la pantalla.
	dirty := make(chan struct{}, 1)
	defer app.Subscribe(func(core.Event) {
		select {
		case dirty <- struct{}{}:
		default:
		}
	})()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-dirty:
				p.Send(refreshMsg{})
				time.Sleep(40 * time.Millisecond)
			}
		}
	}()

	go func() {
		update.Clean()
		c, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		if r, err := update.Check(c); err == nil && r != nil {
			p.Send(releaseMsg{r.Tag, r})
		}
	}()

	_, err := p.Run()
	if u.bye != "" {
		fmt.Println(u.bye)
	}
	if ctx.Err() != nil {
		err = nil // cerrar la terminal es una forma normal de salir
	}
	release()
	if app.Active() {
		fmt.Println(idioma.T("Guardando y apagando los servidores. No cierres esta ventana..."))
		return errors.Join(err, app.Shutdown(shutdownTimeout))
	}
	return errors.Join(err, u.err)
}

// needsASCII detecta terminales que no pueden mostrar los simbolos.
func needsASCII(getenv func(string) string) bool {
	if getenv("TERM") == "linux" { // consola de texto sin escritorio
		return true
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.ToLower(getenv(k)); v != "" {
			return !strings.Contains(v, "utf-8") && !strings.Contains(v, "utf8")
		}
	}
	return false
}

func newUI(app *core.App, o Options) *ui {
	u := &ui{versions: map[string][]provider.Version{}, app: app, opts: o, send: func(tea.Msg) {}, th: newTheme(true), w: 80, h: 24}
	u.push(newHome(u))
	return u
}

func (u *ui) top() screen { return u.stack[len(u.stack)-1] }

func (u *ui) push(s screen) { u.stack = append(u.stack, s) }

func (u *ui) pop() {
	u.popTo(len(u.stack) - 1)
}

// popTo vuelve a dejar n pantallas en la pila.
func (u *ui) popTo(n int) {
	n = max(1, min(n, len(u.stack)))
	for _, s := range u.stack[n:] {
		if c, ok := s.(closer); ok {
			c.close()
		}
	}
	u.stack = u.stack[:n]
}

func (u *ui) newInput(placeholder string) textinput.Model {
	in := textinput.New()
	in.Placeholder = placeholder
	in.Prompt = "❯ "
	st := in.Styles()
	st.Focused.Prompt = u.th.Selected
	st.Focused.Text = lipgloss.NewStyle()
	st.Focused.Placeholder = u.th.Dim
	st.Cursor.Color = u.th.accent
	st.Cursor.Blink = false
	in.SetStyles(st)
	in.SetWidth(40)
	in.Focus()
	return in
}

// notify muestra un aviso breve sobre la ayuda.
func (u *ui) notify(text string, bad bool) tea.Cmd {
	u.toast, u.toastBad = text, bad
	u.toastID++
	id := u.toastID
	return tea.Tick(6*time.Second, func(time.Time) tea.Msg { return clearToast{id} })
}

func (u *ui) fail(err error) tea.Cmd { return u.notify(err.Error(), true) }

func (u *ui) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (u *ui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := u.handle(msg)
	if !u.ticking && u.animated() {
		u.ticking = true
		cmd = tea.Batch(cmd, tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} }))
	}
	return u, cmd
}

func (u *ui) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		u.w, u.h = msg.Width, msg.Height
		return nil
	case tea.BackgroundColorMsg:
		u.th = newTheme(msg.IsDark())
		return nil
	case tickMsg:
		u.ticking = false
		u.frame++
		return nil
	case clearToast:
		if msg.id == u.toastID {
			u.toast = ""
		}
		return nil
	case toastMsg:
		return u.notify(msg.text, msg.bad)
	case worldMsg:
		if u.top() != screen(msg.b) { // se salio de la pantalla mientras se comprobaba
			if msg.w != nil {
				msg.w.Close()
			}
			return nil
		}
		msg.b.busy = ""
		if msg.err != nil {
			return u.fail(msg.err)
		}
		return msg.b.done(msg.w)
	// Estos resultados llegan aunque se haya pasado a otra pantalla.
	case versionsMsg:
		if msg.err == nil {
			u.versions[msg.prov] = msg.all
		}
	case backupsMsg:
		return msg.s.update(msg)
	case wallMsg:
		for _, sc := range u.stack {
			if s, ok := sc.(*serverScreen); ok {
				s.update(msg)
			}
		}
		return nil
	case releaseMsg:
		u.newTag, u.release = msg.tag, msg.r
		return u.notify(fmt.Sprintf(idioma.T("Ya salió CraftEnCasa %s. Está en el menú principal."), msg.tag), false)
	case quitDoneMsg:
		u.err = msg.err
		return tea.Quit
	case tea.KeyPressMsg:
		if u.quitting {
			return nil
		}
		switch msg.String() {
		case "ctrl+c":
			return u.quit()
		case "esc":
			if b, ok := u.top().(backer); ok && b.back() {
				return nil
			}
			if len(u.stack) == 1 {
				u.confirmQuit()
				return nil
			}
			u.pop()
			return nil
		}
	}
	return u.top().update(msg)
}

func (u *ui) confirmQuit() {
	text := idioma.T("¿Cerrar la app?")
	if u.app.Active() {
		text = idioma.T("Hay servidores encendidos. Se guardarán los mundos y se apagarán.")
	}
	u.push(newDialog(u, idioma.T("Salir"), text,
		item{label: idioma.T("Salir"), enter: u.quit},
		item{label: idioma.T("Seguir aquí"), enter: func() tea.Cmd { u.pop(); return nil }}))
}

// quit guarda y apaga todo sin cerrar la pantalla hasta terminar.
func (u *ui) quit() tea.Cmd {
	u.popTo(1) // cierra lo que quede abierto, como la prueba de conexion
	if !u.app.Active() {
		return tea.Quit
	}
	u.quitting = true
	return func() tea.Msg { return quitDoneMsg{u.app.Shutdown(shutdownTimeout)} }
}

func (u *ui) animated() bool {
	if u.quitting {
		return true
	}
	if l, ok := u.top().(loader); ok && l.loading() {
		return true
	}
	for _, s := range u.app.Servers() {
		if st := s.Snapshot().State; st != core.Stopped && st != core.Running && st != core.Sleeping {
			return true
		}
	}
	return false
}

func (u *ui) spin() string {
	f := spinFrames
	if u.opts.ASCII {
		f = spinFramesA
	}
	return u.th.Gold.Render(f[u.frame%len(f)])
}

// status devuelve el icono de estado y su texto, distinguibles tambien sin color.
func (u *ui) status(st core.State) (icon, text string) {
	switch st {
	case core.Stopped:
		return u.th.Dim.Render("○"), u.th.Dim.Render(st.String())
	case core.Running:
		return u.th.Accent.Render("●"), u.th.Accent.Render(st.String())
	}
	if st == core.Sleeping {
		return u.th.Gold.Render("○"), u.th.Gold.Render(st.String())
	}
	return u.spin(), u.th.Gold.Render(st.String())
}

func (u *ui) bar(done, total int64, w int) string {
	p := progress.New(progress.WithColors(u.th.accent), progress.WithFillCharacters('█', '░'), progress.WithWidth(w))
	p.EmptyColor = u.th.dim
	return p.ViewAs(float64(done) / float64(total))
}

func (u *ui) View() tea.View {
	v := tea.NewView(u.render())
	v.AltScreen = true
	v.WindowTitle = "CraftEnCasa"
	return v
}

func (u *ui) render() string {
	if u.opts.ASCII {
		return plain(u.draw())
	}
	return u.draw()
}

func (u *ui) draw() string {
	if u.w < minWidth || u.h < minHeight {
		return fmt.Sprintf(idioma.T("Agranda la ventana\n(mínimo %dx%d)"), minWidth, minHeight)
	}
	w := min(u.w-4, maxWidth)
	top, help := u.top(), []hint(nil)
	var body string

	header := u.th.Selected.Render("CraftEnCasa")
	for _, s := range u.stack {
		if t := s.title(); t != "" {
			header += u.th.Dim.Render(" › ") + t
		}
	}
	footerNote := ""
	if u.toast != "" {
		st, icon := u.th.Accent, "› "
		if u.toastBad {
			st, icon = u.th.Red, "✗ "
		}
		footerNote = st.Render(lipgloss.Wrap(icon+u.toast, w, ""))
	}
	if !u.quitting {
		help = top.help()
	}
	footer := u.helpLine(help, w)
	if footerNote != "" {
		footer = footerNote + "\n" + footer
	}
	bodyH := max(1, u.h-3-lipgloss.Height(footer)-1)
	if u.quitting {
		body = u.quitView()
	} else {
		body = top.view(w, bodyH)
	}
	lines := strings.Split(body, "\n")
	if len(lines) > bodyH {
		lines = lines[:bodyH]
	}
	for len(lines) < bodyH {
		lines = append(lines, "")
	}
	all := append([]string{"", ansi.Truncate(header, w, "…"), ""}, lines...)
	all = append(all, "")
	all = append(all, strings.Split(footer, "\n")...)
	for i, l := range all {
		all[i] = "  " + ansi.Truncate(l, w, "…")
	}
	return strings.Join(all, "\n")
}

func (u *ui) quitView() string {
	out := []string{u.spin() + " " + u.th.Bold.Render(idioma.T("Guardando los mundos y apagando")), "", idioma.T("No cierres esta ventana."), ""}
	for _, s := range u.app.Servers() {
		v := s.Snapshot()
		icon, text := u.status(v.State)
		out = append(out, icon+" "+v.Name+"  "+text)
	}
	return strings.Join(out, "\n")
}

// helpLine reparte las teclas en las lineas que hagan falta, sin cortar ninguna.
func (u *ui) helpLine(hints []hint, w int) string {
	var lines []string
	line := ""
	for _, h := range hints {
		part := u.th.Key.Render(h.key) + " " + u.th.Dim.Render(idioma.T(h.does))
		switch {
		case line == "":
			line = part
		case lipgloss.Width(line)+3+lipgloss.Width(part) > w:
			lines = append(lines, line)
			line = part
		default:
			line += u.th.Dim.Render(" · ") + part
		}
	}
	return strings.Join(append(lines, line), "\n")
}

func (u *ui) box(content string, c lipgloss.Style, w int) string {
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(c.GetForeground()).
		Padding(0, 1).Width(w).Render(content)
}
