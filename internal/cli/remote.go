package cli

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

var remoteLook = core.RemoteLook // las pruebas lo sustituyen

type (
	remoteLookMsg  struct{ a core.RemoteAnswer }
	remoteReadyMsg struct {
		s   *remoteScreen
		t   *cookieremote.Test
		err error
	}
	remoteTickMsg struct{ s *remoteScreen }
)

// remoteScreen prueba si alguien de fuera puede entrar.
type remoteScreen struct {
	u      *ui
	menu   menu
	a      core.RemoteAnswer
	busy   string
	test   *cookieremote.Test
	ctx    context.Context
	cancel context.CancelFunc
}

func openRemote(u *ui) tea.Cmd {
	s := &remoteScreen{u: u}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	u.push(s)
	return s.look()
}

func (s *remoteScreen) look() tea.Cmd {
	s.busy = idioma.T(core.RemoteLooking)
	return func() tea.Msg { return remoteLookMsg{remoteLook(s.ctx)} }
}

func (s *remoteScreen) title() string { return idioma.T(core.RemoteTry) }
func (s *remoteScreen) help() []hint  { return menuHelp }

func (s *remoteScreen) close() {
	s.cancel()
	if s.test != nil {
		s.test.Close() // aqui se espera: la app puede estar cerrandose
	}
}

func (s *remoteScreen) start() tea.Cmd {
	s.busy = idioma.T("Preparando la prueba…")
	var admin []string
	run := func() tea.Msg {
		t, err := core.StartRemoteTest(s.ctx, admin, nil)
		return remoteReadyMsg{s, t, err}
	}
	if runtime.GOOS == "windows" || !firewall.NeedsPermission() {
		return run
	}
	admin = []string{"sudo", "-n"} // la contraseña se pide antes, en esta misma terminal
	return tea.ExecProcess(exec.Command("sudo", "-v"), func(err error) tea.Msg {
		if err != nil {
			return remoteReadyMsg{s, nil, firewall.ErrDenied}
		}
		return run()
	})
}

func (s *remoteScreen) tick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return remoteTickMsg{s} })
}

func (s *remoteScreen) rows() []item {
	back := item{key: "back", label: idioma.T("Volver"), enter: func() tea.Cmd { s.u.pop(); return nil }}
	if s.busy != "" {
		back.label = idioma.T("Cancelar")
		return []item{back}
	}
	if s.test == nil {
		if s.a.Verdict == core.RemoteNo {
			return []item{{key: "again", label: idioma.T("Probar otra vez"), enter: s.look}, back}
		}
		return []item{{key: "go", label: idioma.T(core.RemoteStart), enter: s.start}, back}
	}
	st := s.test.Status()
	if st.Ended {
		return []item{back}
	}
	var out []item
	for i, l := range st.Links {
		out = append(out, item{key: fmt.Sprint("link", i), label: idioma.T("Copiar enlace"), value: l.URL, enter: func() tea.Cmd {
			return tea.Batch(tea.SetClipboard(l.URL), s.u.notify(idioma.T("Enlace enviado al portapapeles"), false))
		}})
	}
	back.label = idioma.T("Terminar la prueba")
	return append(out, back)
}

func (s *remoteScreen) update(msg tea.Msg) tea.Cmd {
	switch m := msg.(type) {
	case remoteLookMsg:
		s.busy, s.a = "", m.a
		return nil
	case remoteReadyMsg:
		if m.s != s {
			return nil
		}
		s.busy = ""
		if m.err != nil {
			return s.u.fail(m.err)
		}
		s.test = m.t
		return s.tick()
	case remoteTickMsg:
		if m.s != s || s.test == nil || s.test.Status().Ended {
			return nil
		}
		return s.tick()
	}
	s.menu.set(s.rows())
	return s.menu.update(msg)
}

func (s *remoteScreen) view(w, h int) string {
	s.menu.set(s.rows())
	text := s.busy
	if text == "" {
		a := s.a
		if s.test != nil {
			a = core.RemoteResult(s.test.Status())
		}
		style := s.u.th.Accent
		if a.Verdict == core.RemoteNo {
			style = s.u.th.Red
		}
		text = style.Render(a.Title) + "\n" + wrap(a.Text, min(w, 76))
		switch {
		case s.test != nil && !s.test.Status().Ended:
			left := max(0, time.Until(s.test.Status().Until)).Round(time.Second)
			text += "\n\n" + wrap(idioma.T(core.RemoteHow)+" "+idioma.T(core.RemotePrivate), min(w, 76)) + "\n" + s.u.th.Dim.Render(fmt.Sprintf(idioma.T("Se cierra sola en %v"), left))
		case s.test == nil && a.Verdict != core.RemoteNo:
			text += "\n\n" + wrap(core.RemoteStartText(), min(w, 76))
		}
	}
	return text + "\n\n" + s.menu.view(s.u, w, h-strings.Count(text, "\n")-2)
}
