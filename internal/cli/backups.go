package cli

import (
	"fmt"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// backupsScreen guarda, restaura y borra copias del mundo de un servidor.
type backupsScreen struct {
	u    *ui
	srv  *core.Server
	list []core.Backup
	err  error
	read bool
	menu menu
}

type backupsMsg struct {
	s    *backupsScreen
	list []core.Backup
	err  error
	done string // resultado de lo que se acaba de hacer
	fail error
}

func (b *backupsScreen) load() tea.Cmd { return b.after("", nil) }

// after hace algo fuera del hilo de la pantalla y vuelve a leer las copias.
func (b *backupsScreen) after(done string, do func() error) tea.Cmd {
	return func() tea.Msg {
		m := backupsMsg{s: b, done: done}
		if do != nil {
			m.fail = do()
		}
		m.list, m.err = b.srv.Backups()
		return m
	}
}

func (b *backupsScreen) title() string { return idioma.T("Copias de seguridad") }
func (b *backupsScreen) help() []hint  { return menuHelp }
func (b *backupsScreen) loading() bool { return !b.read }

func (b *backupsScreen) rows() []item {
	v := b.srv.Snapshot()
	now := item{key: "new", icon: b.u.th.Accent.Render("+"), label: idioma.T("Hacer una copia ahora"), enter: func() tea.Cmd {
		if v.Saving || v.State != core.Running && v.State != core.Stopped {
			return b.u.notify(idioma.T("Espera a que termine lo que está haciendo"), false)
		}
		return b.after(idioma.T("Copia guardada"), func() error { _, err := b.srv.Backup(); return err })
	}}
	if v.State == core.Running {
		now.value = idioma.T("sin parar el juego")
	}
	items := []item{now}
	for i, x := range b.list {
		when, what := x.Label()
		items = append(items, item{key: x.Path, label: when, value: ansiJoin(printable(what), core.Size(x.Size)), gap: i == 0,
			enter: func() tea.Cmd { b.actions(x); return nil }})
	}
	return append(items, item{key: "back", label: idioma.T("Volver"), gap: true, enter: func() tea.Cmd { b.u.pop(); return nil }})
}

func (b *backupsScreen) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(backupsMsg); ok {
		if m.s != b {
			return nil
		}
		b.read, b.list, b.err = true, m.list, m.err
		if m.fail != nil {
			return b.u.fail(m.fail)
		}
		if m.done != "" {
			return b.u.notify(m.done, false)
		}
		return nil
	}
	b.menu.set(b.rows())
	return b.menu.update(msg)
}

func (b *backupsScreen) view(w, h int) string {
	b.menu.set(b.rows())
	v := b.srv.Snapshot()
	head := idioma.T("Elige una copia para restaurarla o borrarla.")
	switch {
	case v.Saving || v.State == core.Working:
		head = b.u.spin() + idioma.T(" Copiando el mundo…")
		if v.Total > 0 {
			head += fmt.Sprintf(" %d %%", v.Done*100/v.Total)
		}
	case b.err != nil:
		head = b.u.th.Red.Render(wrap("✗ "+b.err.Error(), w))
	case !b.read:
		head = b.u.spin() + idioma.T(" Buscando copias…")
	case len(b.list) == 0:
		head = idioma.T("Todavía no hay ninguna copia de este servidor.")
	}
	head = wrap(head, w)
	return head + "\n\n" + b.menu.view(b.u, w, h-height(head)-1)
}

func (b *backupsScreen) actions(x core.Backup) {
	when, _ := x.Label()
	restore := item{label: idioma.T("Restaurar esta copia"), enter: func() tea.Cmd {
		b.u.pop()
		if b.srv.Snapshot().State != core.Stopped {
			return b.u.notify(idioma.T("Detén el servidor antes de restaurar una copia"), true)
		}
		b.u.push(newDialog(b.u, idioma.T("Restaurar"), b.srv.RestoreText(x),
			item{label: idioma.T("Cancelar"), enter: func() tea.Cmd { b.u.pop(); return nil }},
			item{label: idioma.T("Restaurar"), enter: func() tea.Cmd {
				b.u.popTo(len(b.u.stack) - 2) // vuelve al servidor, donde se ve el progreso
				if err := b.srv.Restore(x); err != nil {
					return b.u.fail(err)
				}
				return nil
			}}))
		return nil
	}}
	remove := item{label: idioma.T("Borrar esta copia"), enter: func() tea.Cmd {
		b.u.pop()
		b.u.push(newDialog(b.u, idioma.T("Borrar copia"), idioma.T("Vas a borrar la copia del ")+when+idioma.T(". No se puede deshacer. El mundo actual no se toca."),
			item{label: idioma.T("Cancelar"), enter: func() tea.Cmd { b.u.pop(); return nil }},
			item{label: idioma.T("Borrar la copia"), enter: func() tea.Cmd {
				b.u.pop()
				return b.after(idioma.T("Copia borrada"), func() error { return b.srv.DeleteBackup(x) })
			}}))
		return nil
	}}
	items := []item{restore, remove, {label: idioma.T("Volver"), enter: func() tea.Cmd { b.u.pop(); return nil }}}
	if x.Bad {
		items = items[1:]
	}
	b.u.push(newDialog(b.u, when, idioma.T("Está en ")+printable(x.Path), items...))
}

// openWall explica el permiso y lo pide.
func (s *serverScreen) openWall() tea.Cmd {
	text := core.FirewallText(s.wall) + "\n\n" + idioma.T(core.FirewallAsk)
	cmd := firewall.Shell(s.srv.FirewallTarget())
	if cmd != "" {
		text += idioma.T("\n\nSe ejecutará:\n") + cmd
	}
	s.u.push(newDialog(s.u, "Firewall", text,
		item{label: idioma.T("Ahora no"), enter: func() tea.Cmd { s.u.pop(); return nil }},
		item{label: idioma.T("Dar permiso"), enter: func() tea.Cmd { s.u.pop(); return s.allowWall() }}))
	return nil
}

type wallDoneMsg struct{ err error }

func (s *serverScreen) allowWall() tea.Cmd {
	if runtime.GOOS == "windows" {
		return func() tea.Msg { return wallDoneMsg{s.srv.AllowFirewall()} }
	}
	// sudo pide la contraseña en esta misma terminal.
	argv, err := firewall.Command(s.srv.FirewallTarget())
	if err != nil {
		return s.u.fail(err)
	}
	return tea.ExecProcess(exec.Command("sudo", argv...), func(err error) tea.Msg {
		if err == nil {
			err = s.srv.FirewallAllowed()
		} else {
			err = firewall.ErrDenied
		}
		return wallDoneMsg{err}
	})
}
