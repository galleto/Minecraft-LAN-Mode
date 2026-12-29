package cli

import (
	tea "charm.land/bubbletea/v2"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
)

// deleteScreen confirma el borrado; por defecto guarda una copia del mundo.
type deleteScreen struct {
	u    *ui
	srv  *core.Server
	copy bool
	busy bool
	menu menu
}

type deletedMsg struct {
	s    *deleteScreen
	path string
	err  error
}

func (s *deleteScreen) title() string { return "Eliminar" }
func (s *deleteScreen) help() []hint {
	if s.busy {
		return []hint{{"Esc", "cancelar la copia"}}
	}
	return menuHelp
}
func (s *deleteScreen) loading() bool { return s.busy }

func (s *deleteScreen) back() bool {
	if s.busy {
		s.srv.Stop() // solo cancela si aun no ha empezado a borrar
	}
	return s.busy
}

func (s *deleteScreen) rows() []item {
	items := []item{{key: "cancel", label: "Cancelar", enter: func() tea.Cmd { s.u.pop(); return nil }}}
	if s.srv.HasWorld() {
		items = append(items, toggleRow("copy", "Guardar antes una copia del mundo", &s.copy))
	}
	return append(items, item{key: "delete", icon: s.u.th.Red.Render("✗"), label: "Eliminar para siempre", gap: true, enter: func() tea.Cmd {
		s.busy = true
		return func() tea.Msg { p, err := s.u.app.Delete(s.srv, s.copy); return deletedMsg{s, p, err} }
	}})
}

func (s *deleteScreen) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(deletedMsg); ok {
		s.busy = false
		if m.err != nil {
			if !s.u.app.Has(s.srv) {
				s.u.popTo(1)
			}
			return s.u.fail(m.err)
		}
		s.u.popTo(1)
		text := "Servidor eliminado."
		if m.path != "" {
			text += " Copia del mundo: " + m.path
		}
		return s.u.notify(text, false)
	}
	if s.busy {
		return nil
	}
	s.menu.set(s.rows())
	return s.menu.update(msg)
}

func (s *deleteScreen) view(w, h int) string {
	v := s.srv.Snapshot()
	if s.busy {
		return s.u.spin() + " " + v.Message + "…"
	}
	s.menu.set(s.rows())
	text := "Vas a eliminar «" + v.Name + "»: se borran el servidor y su mundo de este equipo. No se puede deshacer."
	if s.srv.HasWorld() {
		if s.copy {
			text += "\n\nAntes se guardará una copia del mundo en la carpeta backups."
		} else {
			text += "\n\n" + s.u.th.Red.Render("▲ Sin copia, el mundo se pierde para siempre.")
		}
	}
	text = wrap(text, min(w, 76)) + "\n\n"
	if need := len(s.menu.items) + 1; height(text)-1+need > h {
		text = s.u.th.Red.Render("Se borra el servidor y su mundo.") + "\n"
	}
	return text + s.menu.view(s.u, w, h-height(text)+1)
}
