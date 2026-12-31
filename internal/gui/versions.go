package gui

import (
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// pickVersion deja elegir version sin saberse los numeros.
func (u *ui) pickVersion(prov provider.Provider, current string, pick func(string)) {
	body := container.NewStack(container.NewCenter(vbox(10, tag(idioma.T("Buscando versiones de ")+prov.Name()+"…", 14, colDim, false), widget.NewProgressBarInfinite())))
	var m *modal
	m = u.modal(idioma.T("Elegir versión de ")+prov.Name(), 640, fixedHeight(400, body), button(idioma.T("Cancelar"), nil, func() { m.close() }))
	var load func()
	load = func() {
		u.loadVersions(prov, func(all []provider.Version, err error) {
			stopSpin(body)
			if err != nil {
				body.Objects = []fyne.CanvasObject{container.NewVBox(notice(capital(err.Error())+".", colRed, container.NewHBox(button(idioma.T("Reintentar"), nil, load))))}
			} else {
				body.Objects = []fyne.CanvasObject{versionPicker(all, current, func(id string) { m.close(); pick(id) })}
			}
			body.Refresh()
		})
	}
	load()
}

func versionPicker(all []provider.Version, current string, pick func(string)) fyne.CanvasObject {
	latest := provider.Latest(all)
	title := idioma.T("Última versión")
	for _, v := range all {
		if !v.Snapshot {
			if v.Beta { // la mas nueva aun esta en pruebas en este tipo de servidor
				title = idioma.T("Versión recomendada")
			}
			break
		}
	}
	top := newPress(pad(container.NewBorder(nil, nil, nil, tag(latest, 20, colInk, true),
		vbox(0, newLine(title, 16, colInk, true), newLine(idioma.T("La mejor para empezar"), 12, colInk, false))), 10, 16), func() { pick(latest) })
	top.fill, top.hover, top.radius = colGreen, rgb(0x86DA62), 10

	rows := vbox(3)
	note := container.NewStack()
	scroll := container.NewVScroll(rows)
	show := func(list []provider.Version, warn bool) {
		rows.Objects, note.Objects = nil, nil
		if warn {
			note.Add(notice(idioma.T(core.SnapshotWarning), colGold))
		}
		for _, v := range list[:min(len(list), 250)] {
			text, c := "", colDim
			switch {
			case v.ID == current:
				text, c = idioma.T("versión actual"), colGreen
			case v.ID == latest:
				text = idioma.T("recomendada")
			case v.Beta:
				text, c = idioma.T("en pruebas"), colGold
			case v.Snapshot:
				text = "snapshot"
			}
			rows.Add(newPress(pad(container.NewBorder(nil, nil, nil, tag(text, 12, c, false), newLine(v.ID, 14, colText, false)), 7, 12), func() { pick(v.ID) }))
		}
		if len(list) == 0 {
			rows.Add(pad(hint(idioma.T("No hay versiones con ese número.")), 8, 8))
		}
		rows.Refresh()
		note.Refresh()
		scroll.ScrollToTop()
	}

	families := vbox(3)
	var tabs []*press
	search := widget.NewEntry()
	quiet := false
	open := func(i int, list []provider.Version, warn bool) {
		for j, t := range tabs {
			t.fill = color.Transparent
			if j == i {
				t.fill = colRaised
			}
			t.Refresh()
		}
		if i >= 0 {
			quiet = true
			search.SetText("")
			quiet = false
		}
		show(list, warn)
	}
	add := func(label string, list []provider.Version, warn bool) {
		i := len(tabs)
		t := newPress(pad(newLine(label, 14, colText, true), 8, 12), func() { open(i, list, warn) })
		tabs = append(tabs, t)
		families.Add(t)
	}
	start := 0
	for i, f := range provider.Families(all) {
		var list []provider.Version
		for _, v := range all {
			if !v.Snapshot && provider.Family(v.ID) == f {
				list = append(list, v)
				if v.ID == current {
					start = i
				}
			}
		}
		add(f, list, false)
	}
	var snaps []provider.Version
	for _, v := range all {
		if v.Snapshot {
			snaps = append(snaps, v)
		}
	}
	add("Snapshots", snaps, true)

	search.SetPlaceHolder(idioma.T("Buscar un número, por ejemplo 1.20"))
	search.OnChanged = func(q string) {
		if quiet {
			return
		}
		if q = strings.ToLower(strings.TrimSpace(q)); q == "" {
			tabs[start].tap()
			return
		}
		var found, other []provider.Version
		for _, v := range all {
			if strings.Contains(strings.ToLower(v.ID), q) {
				if v.Snapshot {
					other = append(other, v)
				} else {
					found = append(found, v)
				}
			}
		}
		open(-1, append(found, other...), false)
	}
	tabs[start].tap()
	return container.NewBorder(vbox(10, top, search), nil, fixedWidth(130, pad(container.NewVScroll(families), 10, 0)), nil,
		pad(container.NewBorder(note, nil, nil, nil, scroll), 10, 8))
}
