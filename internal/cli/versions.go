package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

type versionsMsg struct {
	prov string
	all  []provider.Version
	err  error
}

func loadVersions(p provider.Provider) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		all, err := p.Versions(ctx, true)
		return versionsMsg{p.ID(), all, err}
	}
}

// versionScreen elige una version: la ultima, por familia o buscando.
type versionScreen struct {
	u       *ui
	name    string
	note    string // aviso sobre la lista
	prov    provider.Provider
	menu    menu
	err     error
	depth   int // pantallas que habia antes de empezar a elegir
	current string
	pick    func(version string) tea.Cmd
	keep    bool // si la version actual existe, se elige sin preguntar
}

func (v *versionScreen) all() []provider.Version { return v.u.versions[v.prov.ID()] }

func openVersions(u *ui, p provider.Provider, current string, keep bool, pick func(string) tea.Cmd) tea.Cmd {
	v := &versionScreen{u: u, name: idioma.T("Versión de ") + p.Name(), prov: p, depth: len(u.stack), current: current, pick: pick, keep: keep}
	v.menu = newSearch(u, idioma.T("escribe un número, por ejemplo 1.20"), v.search)
	u.push(v)
	if v.all() == nil {
		return loadVersions(p)
	}
	return v.fill()
}

func (v *versionScreen) title() string { return v.name }
func (v *versionScreen) loading() bool { return v.all() == nil && v.err == nil }
func (v *versionScreen) back() bool    { return v.menu.back() }

func (v *versionScreen) help() []hint {
	return []hint{{"↑↓", idioma.T("moverse")}, {"Enter", idioma.T("elegir")}, {idioma.T("Escribe"), idioma.T("para buscar")}, {"Esc", idioma.T("volver")}}
}

func (v *versionScreen) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(versionsMsg); ok {
		if m.prov != v.prov.ID() {
			return nil
		}
		if v.err = m.err; m.err == nil {
			return v.fill()
		}
		v.menu.set([]item{{label: idioma.T("Reintentar"), enter: func() tea.Cmd { v.err = nil; return loadVersions(v.prov) }}})
		return nil
	}
	if v.loading() {
		return nil
	}
	return v.menu.update(msg)
}

func (v *versionScreen) view(w, h int) string {
	if v.loading() {
		return v.u.spin() + idioma.T(" Buscando versiones de ") + v.prov.Name() + "…"
	}
	if v.err != nil {
		text := v.u.th.Red.Render(lipgloss.Wrap("✗ "+v.err.Error(), w, ""))
		plainMenu := menu{items: v.menu.items}
		return text + "\n\n" + plainMenu.view(v.u, w, h-lipgloss.Height(text)-1)
	}
	if v.note != "" {
		text := v.u.th.Gold.Render(lipgloss.Wrap("▲ "+v.note, w, ""))
		return text + "\n\n" + v.menu.view(v.u, w, h-lipgloss.Height(text)-1)
	}
	return v.menu.view(v.u, w, h)
}

func (v *versionScreen) choose(id string) func() tea.Cmd {
	return func() tea.Cmd {
		v.u.popTo(v.depth)
		return v.pick(id)
	}
}

func (v *versionScreen) row(ver provider.Version) item {
	it := item{key: ver.ID, label: ver.ID, enter: v.choose(ver.ID)}
	if ver.Snapshot {
		it.value = idioma.T("snapshot, puede fallar")
	} else if ver.Beta {
		it.value = v.prov.Name() + idioma.T(" en pruebas")
	}
	if ver.ID == v.current {
		it.value = idioma.T("versión actual")
	}
	return it
}

// search busca en todas; las estables salen primero y las que empiezan igual, antes.
func (v *versionScreen) search(q string) []item {
	q = strings.ToLower(q)
	var groups [4][]item
	for _, ver := range v.all() {
		id := strings.ToLower(ver.ID)
		if !strings.Contains(id, q) {
			continue
		}
		g := 0
		if !strings.HasPrefix(id, q) {
			g++
		}
		if ver.Snapshot {
			g += 2
		}
		groups[g] = append(groups[g], v.row(ver))
	}
	return slices.Concat(groups[:]...)
}

func (v *versionScreen) fill() tea.Cmd {
	if _, ok := provider.Find(v.all(), v.current); ok && v.keep {
		return v.choose(v.current)()
	}
	latest := provider.Latest(v.all())
	v.menu.set([]item{
		{key: "latest", label: idioma.T("Última versión (recomendada)"), value: latest, enter: v.choose(latest)},
		{key: "other", label: idioma.T("Elegir otra"), value: idioma.T("por familia: ") + strings.Join(provider.Families(v.all()), ", "), enter: v.openFamilies},
		{key: "snap", label: "Snapshots", value: idioma.T("versiones de prueba"), enter: v.openSnapshots, gap: true},
	})
	return nil
}

func (v *versionScreen) sub(name, note string, items []item) {
	s := &versionScreen{u: v.u, name: name, note: note, prov: v.prov, depth: v.depth, current: v.current, pick: v.pick}
	s.menu = newSearch(v.u, idioma.T("escribe un número, por ejemplo 1.20"), s.search)
	s.menu.items = items
	v.u.push(s)
}

func (v *versionScreen) openFamilies() tea.Cmd {
	var items []item
	for _, f := range provider.Families(v.all()) {
		var members []item
		for _, ver := range v.all() {
			if !ver.Snapshot && provider.Family(ver.ID) == f {
				members = append(members, v.row(ver))
			}
		}
		count := fmt.Sprintf(idioma.T("%d versiones, la última es %s"), len(members), members[0].label)
		if len(members) == 1 {
			count = members[0].label
		}
		items = append(items, item{key: f, label: f, value: count,
			enter: func() tea.Cmd { v.sub(f, "", members); return nil }})
	}
	v.sub(idioma.T("Elegir otra"), "", items)
	return nil
}

func (v *versionScreen) openSnapshots() tea.Cmd {
	var items []item
	for _, ver := range v.all() {
		if ver.Snapshot {
			it := v.row(ver)
			if it.key != v.current {
				it.value = ""
			}
			items = append(items, it)
		}
	}
	v.sub("Snapshots", idioma.T(core.SnapshotWarning), items)
	return nil
}
