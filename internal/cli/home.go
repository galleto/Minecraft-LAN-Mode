package cli

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/version"
)

type home struct {
	u    *ui
	menu menu
}

func newHome(u *ui) *home { return &home{u: u} }

func (s *home) title() string { return "" }
func (s *home) help() []hint {
	return []hint{{"↑↓", "moverse"}, {"Enter", "elegir"}, {"Esc", "salir"}}
}

func (s *home) rows() []item {
	var items []item
	for _, srv := range s.u.app.Servers() {
		v := srv.Snapshot()
		icon, state := s.u.status(v.State)
		place := core.MarkLocal
		if v.Remote {
			place = core.MarkRemote
		}
		items = append(items, item{key: v.ID, icon: icon, label: v.Name,
			value: ansiJoin(providerName(v.Provider)+" "+v.Version, place, state),
			enter: func() tea.Cmd { s.u.push(newServerScreen(s.u, srv)); return nil }})
	}
	return append(items,
		item{key: "+", icon: s.u.th.Accent.Render("+"), label: "Crear servidor", gap: true,
			enter: func() tea.Cmd { return openCreate(s.u) }},
		item{key: "report", icon: s.u.th.Accent.Render("!"), label: "Reportar un problema", enter: func() tea.Cmd { return s.u.report(nil) }},
		item{key: "x", icon: s.u.th.Dim.Render("✗"), label: "Salir",
			enter: func() tea.Cmd { s.u.confirmQuit(); return nil }})
}

func ansiJoin(parts ...string) string { return strings.Join(parts, "  ") }

func (s *home) update(msg tea.Msg) tea.Cmd {
	s.menu.set(s.rows())
	return s.menu.update(msg)
}

func (s *home) view(w, h int) string {
	s.menu.set(s.rows())
	head := s.u.th.Bold.Render("Tu servidor en casa") + s.u.th.Dim.Render("   "+version.Author()) + "\n\n"
	if len(s.u.app.Servers()) == 0 {
		head += wrap("Todavía no hay ningún servidor. Pulsa Enter para crear el primero.", w) + "\n\n"
	}
	// El logo mas grande que quepa sin tapar el menu.
	for _, logo := range []string{s.u.th.bigLogo("CRAFTENCASA"), s.u.th.logo("CRAFTENCASA", s.u.opts.ASCII)} {
		if lipgloss.Width(logo) <= w && height(logo)+1+height(head)+len(s.menu.items) <= h {
			head = logo + "\n\n" + head
			break
		}
	}
	return head + s.menu.view(s.u, w, h-height(head)+1)
}

func providerName(id string) string {
	if p, err := provider.Get(id); err == nil {
		return p.Name()
	}
	return id
}
