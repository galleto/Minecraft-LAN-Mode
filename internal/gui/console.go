package gui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
)

const (
	maxConsole  = 2000
	consoleText = 13
	hourCols    = 10 // la hora y dos espacios
)

// consoleRow es una fila ya cortada al ancho de la ventana.
type consoleRow struct {
	hour, text string
	color      color.Color
}

// consoleView es la consola: la usan la pestaña y la ventana aparte.
type consoleView struct {
	u    *ui
	srv  *core.Server
	root fyne.CanvasObject

	lines  []logline.Line
	next   int
	rows   []consoleRow
	cols   int
	char   float32
	list   *widget.List
	latest *widget.Button
	empty  *fyne.Container
	input  *historyEntry
	send   *widget.Button
	quick  []*widget.Button
	live   bool
}

func newConsoleView(u *ui, s *core.Server, detach func()) *consoleView {
	c := &consoleView{u: u, srv: s, live: true}
	size := fyne.MeasureText("M", consoleText, fyne.TextStyle{Monospace: true})
	c.char = size.Width
	c.list = widget.NewList(func() int { return len(c.rows) },
		func() fyne.CanvasObject {
			h, t := canvas.NewText("", colDim), canvas.NewText("", colText)
			for _, x := range []*canvas.Text{h, t} {
				x.TextSize = consoleText
				x.TextStyle.Monospace = true
			}
			return container.New(rowLayout{c.char, size.Height + 3}, h, t)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= len(c.rows) {
				return
			}
			r := c.rows[i]
			h, t := o.(*fyne.Container).Objects[0].(*canvas.Text), o.(*fyne.Container).Objects[1].(*canvas.Text)
			h.Text, t.Text, t.Color = r.hour, r.text, r.color
			h.Refresh()
			t.Refresh()
		})
	c.list.HideSeparators = true
	c.list.OnSelected = func(widget.ListItemID) { c.list.UnselectAll() }

	c.latest = primary(idioma.T("Ver lo último"), theme.MoveDownIcon(), func() { c.list.ScrollToBottom(); c.latest.Hide() })
	c.latest.Hide()
	c.empty = container.NewCenter(newLine(idioma.T("Aquí saldrán los mensajes cuando inicies el servidor"), 14, colDim, false))
	c.empty.Objects[0].(*line).fixed = true

	c.input = newHistoryEntry(idioma.T("Escribe un comando y pulsa Enter, por ejemplo: time set day"), c.run)
	c.send = primary(idioma.T("Enviar"), theme.MailSendIcon(), func() { c.run(c.input.Text) })

	bar := hbox(6)
	for _, q := range [][2]string{{idioma.T("Día"), "time set day"}, {idioma.T("Noche"), "time set night"}, {idioma.T("Sin lluvia"), "weather clear"}, {idioma.T("Guardar mundo"), "save-all"}} {
		if q[1] == "save-all" && s.Snapshot().Pure() {
			continue // Bedrock guarda solo y no tiene ese comando
		}
		b := button(q[0], nil, func() { c.command(q[1]) })
		c.quick = append(c.quick, b)
		bar.Add(b)
	}
	copyAll := widget.NewButtonWithIcon(idioma.T("Copiar todo"), theme.ContentCopyIcon(), c.copyAll)
	right := hbox(6, copyAll)
	if detach != nil {
		right.Add(button(idioma.T("Abrir en otra ventana"), theme.ViewFullScreenIcon(), detach))
	}
	list := container.New(onResize{c.fit}, container.NewThemeOverride(c.list, bare{lanTheme{}}))
	screen := container.NewStack(box(rgb(0x0D110D), 12), pad(list, 10, 12), c.empty,
		container.NewBorder(nil, pad(container.NewCenter(c.latest), 12, 0), nil, nil))
	c.root = container.NewBorder(pad(container.NewBorder(nil, nil, nil, right, container.NewHScroll(bar)), 0, 0),
		container.NewBorder(nil, nil, nil, c.send, c.input), nil, nil, pad(screen, 10, 0))
	c.pull()
	return c
}

// rowLayout coloca la hora y el texto en columnas fijas.
type rowLayout struct{ char, height float32 }

func (l rowLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(10, l.height) }
func (l rowLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	x := l.char * hourCols
	o[0].Move(fyne.NewPos(0, 0))
	o[0].Resize(fyne.NewSize(x, s.Height))
	o[1].Move(fyne.NewPos(x, 0))
	o[1].Resize(fyne.NewSize(max(0, s.Width-x), s.Height))
}

// fit vuelve a cortar las lineas si cambia el ancho.
func (c *consoleView) fit(size fyne.Size) {
	cols := max(20, int(size.Width/c.char)-hourCols-2)
	if cols == c.cols {
		return
	}
	c.cols = cols
	bottom := c.atBottom()
	c.rows = c.rows[:0]
	for _, l := range c.lines {
		c.rows = append(c.rows, wrapLine(l, cols)...)
	}
	c.list.Refresh()
	if bottom {
		c.list.ScrollToBottom()
	}
}

func wrapLine(l logline.Line, cols int) []consoleRow {
	tone := color.Color(colText)
	switch l.Level {
	case logline.Error:
		tone = colRed
	case logline.Warn:
		tone = colGold
	case logline.Chat:
		tone = colSky
	case logline.Detail:
		tone = colDim
	}
	hour := l.Hour
	if len(hour) > hourCols-2 { // formatos con mas datos: "10:20:30 WARN"
		hour = hour[:hourCols-2]
	}
	var out []consoleRow
	text := []rune(l.Text)
	for {
		n := len(text)
		if n > cols {
			n = cols
			for i := cols; i > cols/2; i-- { // mejor cortar en un espacio
				if text[i] == ' ' {
					n = i
					break
				}
			}
		}
		out = append(out, consoleRow{hour, string(text[:n]), tone})
		text = text[n:]
		if len(text) == 0 {
			return out
		}
		if text[0] == ' ' {
			text = text[1:]
		}
		hour = ""
	}
}

func (c *consoleView) atBottom() bool {
	h := fyne.MeasureText("M", consoleText, fyne.TextStyle{Monospace: true}).Height + 3
	return c.list.GetScrollOffset()+c.list.Size().Height >= float32(len(c.rows))*h-h*1.5
}

// pull añade lo nuevo y solo baja sola si ya se estaba viendo el final.
func (c *consoleView) pull() {
	if on := c.srv.Snapshot().State == core.Running || c.srv.Snapshot().State == core.Starting; on != c.live {
		c.live = on
		for _, b := range append([]*widget.Button{c.send}, c.quick...) {
			if on {
				b.Enable()
			} else {
				b.Disable()
			}
		}
	}
	fresh, next := c.srv.LogSince(c.next)
	c.next = next
	visible(c.empty, len(c.lines)+len(fresh) == 0)
	if len(fresh) == 0 {
		return
	}
	bottom := c.atBottom()
	for _, raw := range fresh {
		l := logline.Parse(raw)
		c.lines = append(c.lines, l)
		if c.cols > 0 {
			c.rows = append(c.rows, wrapLine(l, c.cols)...)
		}
	}
	if extra := len(c.lines) - maxConsole; extra > 0 {
		cut := 0
		if c.cols > 0 {
			for _, l := range c.lines[:extra] {
				cut += len(wrapLine(l, c.cols))
			}
		}
		c.lines = append([]logline.Line{}, c.lines[extra:]...)
		c.rows = append([]consoleRow{}, c.rows[cut:]...)
	}
	c.list.Refresh()
	if bottom {
		c.list.ScrollToBottom()
	}
	visible(c.latest, !bottom)
}

func (c *consoleView) run(text string) {
	if text = strings.TrimSpace(text); text == "" {
		return
	}
	if c.command(text) {
		c.input.done(text)
	}
}

func (c *consoleView) command(text string) bool {
	if err := c.srv.Command(text); err != nil {
		c.u.fail(err)
		return false
	}
	c.list.ScrollToBottom()
	c.latest.Hide()
	return true
}

func (c *consoleView) copyAll() {
	var b strings.Builder
	for _, l := range c.lines {
		b.WriteString(strings.TrimSpace(l.Hour+" "+l.Text) + "\n")
	}
	c.u.fy.Clipboard().SetContent(b.String())
	c.u.toast(idioma.T("Mensajes de la consola copiados"), false)
}

// historyEntry recupera los comandos anteriores con las flechas.
type historyEntry struct {
	widget.Entry
	past []string
	at   int
}

func newHistoryEntry(placeholder string, send func(string)) *historyEntry {
	e := &historyEntry{}
	e.ExtendBaseWidget(e)
	e.SetPlaceHolder(placeholder)
	e.OnSubmitted = send
	return e
}

func (e *historyEntry) done(text string) {
	if len(e.past) == 0 || e.past[len(e.past)-1] != text {
		e.past = append(e.past, text)
	}
	e.at = len(e.past)
	e.SetText("")
}

func (e *historyEntry) TypedKey(k *fyne.KeyEvent) {
	step := map[fyne.KeyName]int{fyne.KeyUp: -1, fyne.KeyDown: 1}[k.Name]
	if step == 0 {
		e.Entry.TypedKey(k)
		return
	}
	at := e.at + step
	if at < 0 || at > len(e.past) {
		return
	}
	e.at = at
	text := ""
	if at < len(e.past) {
		text = e.past[at]
	}
	e.SetText(text)
	e.CursorColumn = len([]rune(text))
	e.Refresh()
}

type consoleWindow struct {
	win  fyne.Window
	view *consoleView
}

// detach abre la consola en su propia ventana, o la trae delante si ya esta abierta.
func (u *ui) detach(s *core.Server) {
	if w := u.consoles[s]; w != nil {
		w.win.RequestFocus()
		return
	}
	w := &consoleWindow{win: u.fy.NewWindow(s.Snapshot().Name + idioma.T(" — Consola")), view: newConsoleView(u, s, nil)}
	u.consoles[s] = w
	w.win.SetPadded(false)
	w.win.SetContent(container.NewStack(canvas.NewRectangle(colBack), pad(w.view.root, 14, 14)))
	w.win.Resize(fyne.NewSize(860, 520))
	w.win.SetOnClosed(func() { delete(u.consoles, s) })
	w.win.Show()
	w.win.Canvas().Focus(w.view.input)
}
