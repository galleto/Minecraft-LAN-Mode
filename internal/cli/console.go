package cli

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
)

const maxConsole = 2000

type console struct {
	u       *ui
	srv     *core.Server
	log     viewport.Model
	input   textinput.Model
	lines   []string // con color
	next    int
	history []string
	at      int // posicion en history; len(history) es la linea nueva
	unseen  bool
}

func newConsole(u *ui, srv *core.Server) *console {
	c := &console{u: u, srv: srv, log: viewport.New(), input: u.newInput(idioma.T("escribe un comando, por ejemplo: time set day"))}
	c.log.SoftWrap = true
	c.input.CharLimit = 1000
	c.resize()
	c.pull()
	c.log.GotoBottom()
	return c
}

func (c *console) title() string { return idioma.T("Consola") }

func (c *console) help() []hint {
	return []hint{{"Esc", idioma.T("volver al menú sin detener el servidor")}, {"Enter", idioma.T("enviar")},
		{"↑↓", idioma.T("comandos anteriores")}, {idioma.T("RePág/AvPág"), idioma.T("ver mensajes")}}
}

func (c *console) resize() {
	w := min(c.u.w-4, maxWidth)
	c.log.SetWidth(max(1, w-4))
	c.input.SetWidth(max(1, w-8))
}

// pull añade lo nuevo y solo baja sola si ya se estaba viendo el final.
func (c *console) pull() {
	fresh, next := c.srv.LogSince(c.next)
	c.next = next
	if len(fresh) == 0 {
		return
	}
	follow := c.log.AtBottom()
	for _, l := range fresh {
		c.lines = append(c.lines, c.paint(l))
	}
	if len(c.lines) > maxConsole {
		c.lines = append([]string{}, c.lines[len(c.lines)-maxConsole:]...)
	}
	c.log.SetContentLines(c.lines)
	if follow {
		c.log.GotoBottom()
	} else {
		c.unseen = true
	}
}

func (c *console) update(msg tea.Msg) tea.Cmd {
	c.pull()
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "enter":
			return c.send()
		case "up":
			c.recall(-1)
			return nil
		case "down":
			c.recall(1)
			return nil
		case "pgup":
			c.log.PageUp()
			return nil
		case "pgdown":
			c.log.PageDown()
			return nil
		case "ctrl+end":
			c.log.GotoBottom()
			return nil
		}
	}
	var cmd tea.Cmd
	c.input, cmd = c.input.Update(msg)
	return cmd
}

func (c *console) send() tea.Cmd {
	text := strings.TrimSpace(c.input.Value())
	if text == "" {
		return nil
	}
	if err := c.srv.Command(text); err != nil {
		return c.u.fail(err)
	}
	if len(c.history) == 0 || c.history[len(c.history)-1] != text {
		c.history = append(c.history, text)
	}
	c.at = len(c.history)
	c.input.Reset()
	c.log.GotoBottom()
	return nil
}

func (c *console) recall(dir int) {
	at := c.at + dir
	if at < 0 || at > len(c.history) {
		return
	}
	c.at = at
	if at == len(c.history) {
		c.input.Reset()
		return
	}
	c.input.SetValue(c.history[at])
	c.input.CursorEnd()
}

func (c *console) view(w, h int) string {
	icon, state := c.u.status(c.srv.Snapshot().State)
	head := icon + " " + state
	follow := c.log.AtBottom()
	c.resize()
	c.log.SetHeight(max(1, h-6)) // estado, marco de mensajes y caja de escribir
	if follow {
		c.log.GotoBottom()
		c.unseen = false
	} else if c.unseen {
		head += c.u.th.Gold.Render(idioma.T("   ↓ Hay mensajes nuevos: pulsa AvPág"))
	} else {
		head += c.u.th.Dim.Render(idioma.T("   Viendo mensajes anteriores"))
	}
	body := c.log.View()
	if len(c.lines) == 0 {
		c.log.SetContent(c.u.th.Dim.Render(idioma.T("Aquí saldrán los mensajes cuando inicies el servidor.")))
		body = c.log.View()
	}
	return head + "\n" + c.u.box(body, c.u.th.Dim, w) + "\n" + c.u.box(c.input.View(), c.u.th.Accent, w)
}

func (c *console) paint(raw string) string {
	l, th := logline.Parse(raw), c.u.th
	switch l.Level {
	case logline.Detail:
		return th.Dim.Render(l.Text)
	case logline.Error:
		l.Text = th.Red.Render("✗ " + l.Text)
	case logline.Warn:
		l.Text = th.Gold.Render("▲ " + l.Text)
	case logline.Chat:
		l.Text = th.Info.Render(l.Text)
	}
	return th.Dim.Render(l.Hour) + " " + l.Text
}
