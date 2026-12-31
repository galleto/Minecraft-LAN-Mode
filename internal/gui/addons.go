package gui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// addonsTab busca, instala y quita plugins o mods.
type addonsTab struct {
	p      *serverPage
	root   *fyne.Container
	mine   *fyne.Container
	share  *fyne.Container // lo que necesitan los amigos
	status *fyne.Container
	scroll *container.Scroll
	kind   provider.AddonKind // la que se busca; Arclight tiene dos
	shop   *catalog
	built  string // tipo y version para los que se hizo la pestaña
	key    string
	rows   string
	list   []core.Addon
}

func newAddonsTab(p *serverPage) *addonsTab {
	return &addonsTab{p: p, root: container.NewStack()}
}

// addonsTitle es el nombre de la pestaña.
func addonsTitle(serverType string) string {
	if kinds := provider.AddonsFor(serverType); len(kinds) == 1 {
		return capital(kinds[0].Many)
	}
	return idioma.T("Plugins y mods")
}

func (t *addonsTab) refresh(v core.Snapshot) {
	set, _ := t.p.srv.Settings()
	if built := fmt.Sprint(v.Provider, " ", v.Version, set.Bedrock); built != t.built {
		t.built, t.key, t.rows = built, "", ""
		t.build(v)
	}
	key := fmt.Sprint(v.State, v.Message, v.Err, v.Done*100/max(1, v.Total))
	if t.mine == nil || key == t.key {
		return
	}
	t.key = key
	t.showStatus(v)
	if v.State != core.Working {
		t.list = t.p.srv.Addons()
	}
	if rows := fmt.Sprint(v.State, t.list); rows != t.rows { // no en cada avance de la descarga
		t.rows = rows
		t.showMine(v)
		t.shop.show()
	}
}

func (t *addonsTab) build(v core.Snapshot) {
	if t.shop != nil {
		t.shop.stop()
	}
	t.mine, t.shop = nil, nil
	kinds := provider.AddonsFor(v.Provider)
	if len(kinds) == 0 {
		list := vbox(12, notice(idioma.T("Este servidor es Vanilla: el Minecraft de siempre, sin nada añadido. Para agregarle cosas hay que cambiarlo de tipo. El mundo se conserva y antes se guarda una copia."), colSky))
		for _, s := range provider.Styles()[1:3] {
			prov, err := provider.Get(s.Types[0]) // el recomendado
			if err != nil {
				continue
			}
			list.Add(card(container.NewBorder(nil, nil, nil, centerV(button(idioma.T("Usar ")+s.ID, nil, func() { t.p.toType(prov) })),
				centerV(vbox(2, newLine(s.Name+": "+prov.Name()+idioma.T(", recomendado"), 16, colText, true), hint(s.About+". "+s.World))))))
		}
		list.Add(hint(idioma.T("Los demás tipos están en Panel > Cambiar tipo.")))
		t.root.Objects = []fyne.CanvasObject{container.NewVScroll(list)}
		t.root.Refresh()
		return
	}
	if _, ok := provider.AddonKindIn(v.Provider, t.kind.Dir); !ok {
		t.kind = kinds[0]
	}
	t.kind, _ = provider.AddonKindIn(v.Provider, t.kind.Dir)
	kind := t.kind
	set, _ := t.p.srv.Settings()
	bedrock, warning := set.Bedrock, idioma.T(core.AddonWarning)
	if bedrock && kind.Dir == "mods" {
		warning = idioma.T(core.BedrockModsHelp) + " " + warning
	}
	t.mine, t.share, t.status = vbox(6), container.NewStack(), container.NewStack()
	t.shop = newCatalog(t.p.u, kind.Name, example(kind.Name))
	t.shop.fit = t.fit
	t.shop.find = func(ctx context.Context, q provider.Query) ([]provider.Addon, error) {
		q.Dir = kind.Dir
		q.ServerOnly = kind.Dir == "mods" && bedrock
		return searchAddons(ctx, v.Provider, v.Version, q)
	}
	t.shop.action = func(a provider.Addon) *widget.Button {
		have := slices.ContainsFunc(t.list, func(x core.Addon) bool { return x.ID == a.ID })
		b := button(idioma.T("Instalar"), theme.DownloadIcon(), func() {
			t.do(t.p.srv.InstallAddon(core.Wanted{ID: a.ID, Title: show(a.Title), Dir: kind.Dir}))
		})
		if have {
			b = button(idioma.T("Instalado"), theme.ConfirmIcon(), nil)
		}
		if have || t.p.srv.Snapshot().State != core.Stopped {
			b.Disable()
		}
		return b
	}
	file := button(idioma.T("Subir un archivo"), theme.UploadIcon(), func() {
		t.p.u.pickPath(idioma.T("Añadir un ")+kind.Name, idioma.T("Elige el archivo .jar. También puedes arrastrarlo a la ventana."), world.KindJar, t.add)
	})
	var title fyne.CanvasObject = newLine(idioma.T("Añadir ")+kind.Many, 16, colText, true)
	if len(kinds) > 1 {
		var labels []string
		for _, k := range kinds {
			labels = append(labels, capital(k.Many))
		}
		at := slices.IndexFunc(kinds, func(k provider.AddonKind) bool { return k.Dir == kind.Dir })
		title = hbox(10, tag(idioma.T("Añadir"), 16, colText, true), newSegments(labels, at, true, func(i int) {
			t.kind, t.built = kinds[i], ""
			t.refresh(t.p.srv.Snapshot())
		}))
	}
	t.scroll = container.NewVScroll(vbox(12, t.status, t.mine, t.share,
		card(vbox(10, container.NewBorder(nil, nil, nil, centerV(file), centerV(title)), t.shop.head,
			hint(idioma.T("Solo salen los que tienen versión para tu ")+providerName(v.Provider)+" "+v.Version+idioma.T(". Vienen de Modrinth. ")+warning))),
		t.shop.found))
	t.root.Objects = []fyne.CanvasObject{t.scroll}
	t.root.Refresh()
	t.shop.search()
}

func example(kind string) string {
	return map[string]string{"plugin": "homes", "mod": "voice chat", "modpack": "cobblemon"}[kind]
}

// fit recoloca todo: lo de dentro cambia de alto.
func (t *addonsTab) fit() {
	t.scroll.Content.Refresh()
	t.scroll.Refresh()
}

func (t *addonsTab) showStatus(v core.Snapshot) {
	stopSpin(t.status)
	t.status.Objects = nil
	switch {
	case v.State == core.Working && v.Total > 0:
		bar := newBar()
		bar.SetValue(float64(v.Done) / float64(v.Total))
		t.status.Add(card(vbox(10, newLine(v.Message+"…", 14, colText, true), slim(bar))))
	case v.State == core.Working:
		t.status.Add(card(newLine(v.Message+"…", 14, colText, true)))
	case v.State != core.Stopped:
		t.status.Add(notice(idioma.T("Detén el servidor para añadir o quitar. Los cambios se cargan al iniciarlo."), colSky))
	case v.Err != nil:
		t.status.Add(notice(capital(v.Err.Error()), colRed))
	case v.Message != "":
		t.status.Add(notice(v.Message, colGreen))
	}
	visible(t.status, len(t.status.Objects) > 0)
	t.fit()
}

func (t *addonsTab) showMine(v core.Snapshot) {
	stopped := v.State == core.Stopped
	update := button(idioma.T("Actualizar todos"), theme.ViewRefreshIcon(), func() { t.do(t.p.srv.UpdateAddons()) })
	known := false
	rows := vbox(6)
	for _, a := range t.list {
		known = known || a.ID != ""
		about := a.Version
		switch {
		case a.Bedrock:
			about += idioma.T("  ·  lo pone la app para los de Bedrock")
		case a.ForEveryone:
			about += idioma.T("  ·  tus amigos también lo necesitan")
		case a.ID == "":
			about += idioma.T("  ·  puesto a mano")
		}
		if !a.On {
			about += idioma.T("  ·  apagado")
		}
		var right fyne.CanvasObject = container.NewStack()
		if stopped && !a.Bedrock {
			right = hbox(10, centerV(newToggle(a.On, func(on bool) { t.do(t.p.srv.SwitchAddon(a, on)) })),
				widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { t.remove(a) }))
		}
		rows.Add(container.NewStack(box(colRaised, 10), pad(container.NewBorder(nil, nil, nil, centerV(right),
			centerV(vbox(1, newLine(a.Title, 14, colText, true), newLine(strings.TrimPrefix(about, "  ·  "), 12, colDim, false)))), 8, 12)))
	}
	if len(t.list) == 0 {
		rows.Add(hint(idioma.T("Todavía no hay ") + t.kind.Many + idioma.T(". Busca uno aquí abajo o sube tu archivo.")))
	}
	if !stopped {
		update.Disable()
	}
	visible(update, known)
	t.mine.Objects = []fyne.CanvasObject{card(vbox(10, container.NewBorder(nil, nil, nil, update,
		centerV(newLine(idioma.T("En este servidor"), 16, colText, true))), rows))}
	t.share.Objects = nil
	if c := t.p.friendsCard(); c != nil {
		t.share.Objects = []fyne.CanvasObject{c}
	}
	visible(t.share, len(t.share.Objects) > 0)
	t.fit()
}

func (t *addonsTab) do(err error) {
	if err != nil {
		t.p.u.fail(err)
	}
	t.key, t.rows = "", "" // tambien si no cambio nada: el interruptor vuelve a su sitio
	t.refresh(t.p.srv.Snapshot())
}

func (t *addonsTab) add(path string) {
	title, err := t.p.srv.AddFile(path)
	if err == nil {
		t.p.u.toast(title+idioma.T(" está añadido"), false)
	}
	t.do(err)
}

func (t *addonsTab) remove(a core.Addon) {
	t.p.u.ask(idioma.T("Quitar ")+a.Title, t.p.srv.RemoveAddonText(a), idioma.T("Quitar"), true, func() { t.do(t.p.srv.RemoveAddon(a)) })
}

// dropped atiende un .jar arrastrado a la ventana. Devuelve false si no es un .jar.
func (u *ui) dropped(path string) bool {
	if !strings.HasSuffix(strings.ToLower(path), ".jar") {
		return false
	}
	p := u.pages[u.selected]
	if p == nil {
		u.toast(idioma.T("Abre primero el servidor donde lo quieres poner"), true)
		return true
	}
	if len(p.srv.AddonKinds()) == 0 {
		u.toast(idioma.T("Este servidor no usa plugins ni mods: cambia su tipo primero"), true)
		return true
	}
	p.open(addonsIndex)
	p.addons.add(path)
	return true
}
