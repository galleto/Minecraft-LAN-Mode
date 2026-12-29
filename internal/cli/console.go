package cli

import (
	"regexp"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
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
	c := &console{u: u, srv: srv, log: viewport.New(), input: u.newInput("escribe un comando, por ejemplo: time set day")}
	c.log.SoftWrap = true
	c.input.CharLimit = 1000
	c.resize()
	c.pull()
	c.log.GotoBottom()
	return c
}

func (c *console) title() string { return "Consola" }

func (c *console) help() []hint {
	return []hint{{"Esc", "volver al menú sin detener el servidor"}, {"Enter", "enviar"},
		{"↑↓", "comandos anteriores"}, {"RePág/AvPág", "ver mensajes"}}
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
		c.lines = append(c.lines, c.paint(cleanLine(l)))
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
		head += c.u.th.Gold.Render("   ↓ Hay mensajes nuevos: pulsa AvPág")
	} else {
		head += c.u.th.Dim.Render("   Viendo mensajes anteriores")
	}
	body := c.log.View()
	if len(c.lines) == 0 {
		c.log.SetContent(c.u.th.Dim.Render("Aquí saldrán los mensajes cuando inicies el servidor."))
		body = c.log.View()
	}
	return head + "\n" + c.u.box(body, c.u.th.Dim, w) + "\n" + c.u.box(c.input.View(), c.u.th.Accent, w)
}

// cleanLine quita codigos de control: un jugador podria mandarlos por el chat.
func cleanLine(l string) string {
	l = strings.ReplaceAll(ansi.Strip(l), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r < 32 || r >= 127 && r < 160 {
			return -1
		}
		return r
	}, l)
}

var logRE = regexp.MustCompile(`^(\[[^\]]*\](?: \[[^\]]*\])?): (.*)$`)

func splitLog(l string) (prefix, text string) {
	if m := logRE.FindStringSubmatch(l); m != nil {
		return m[1], strings.TrimPrefix(m[2], "System chat: ")
	}
	return "", l
}

func (c *console) paint(l string) string {
	prefix, text := splitLog(l)
	th := c.u.th
	if prefix == "" {
		return th.Dim.Render(l) // detalles de un error, por ejemplo
	}
	hour := prefix
	if i := strings.IndexByte(prefix, ']'); i > 0 {
		hour = strings.TrimSuffix(prefix[1:i], " INFO")
	}
	switch {
	case strings.Contains(prefix, "ERROR") || strings.Contains(prefix, "FATAL"):
		text = th.Red.Render("✗ " + text)
	case strings.Contains(prefix, "WARN"):
		text = th.Gold.Render("▲ " + text)
	case strings.HasPrefix(text, "<"):
		text = th.Info.Render(text)
	}
	return th.Dim.Render(hour) + " " + text
}
