package gui

import (
	"context"
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// Las pruebas los sustituyen.
var (
	searchAddons = provider.SearchAddons
	searchPacks  = provider.FindPacks
	resolvePack  = provider.ResolvePack
	openPack     = provider.OpenPack
	findAny      = provider.FindAny
	fitMods      = provider.FitMods
	resolveCurse = provider.ResolveCurse
	curseOn      = provider.Curse

	bedrockModVersion = provider.BedrockModVersion
)

// catalog busca en Modrinth por texto y por categoria. Lo usan la pestaña de plugins y
// mods, y la pagina de crear.
type catalog struct {
	u       *ui
	find    func(context.Context, provider.Query) ([]provider.Addon, error)
	action  func(provider.Addon) *widget.Button // boton de cada resultado
	fit     func()                              // recoloca lo que lo contiene
	head    fyne.CanvasObject
	found   *fyne.Container
	entry   *widget.Entry
	topic   string
	results []provider.Addon
	empty   func(text string) fyne.CanvasObject // que enseñar si no esta lo que se busca; puede ser nil
	asked   string                              // lo que se busco
	turn    int
	cancel  context.CancelFunc
}

// newCatalog: kind es "plugin", "mod" o "modpack".
func newCatalog(u *ui, kind, example string) *catalog {
	c := &catalog{u: u, found: vbox(6), entry: widget.NewEntry()}
	c.entry.SetPlaceHolder(idioma.T("Buscar, por ejemplo: ") + example)
	c.entry.OnSubmitted = func(string) { c.search() }
	topics := provider.Topics(kind)
	var labels []string
	for _, t := range topics {
		labels = append(labels, t.Label)
	}
	chips := container.NewHScroll(newSegments(labels, 0, true, func(i int) { c.topic = topics[i].ID; c.search() }))
	c.head = vbox(8, container.NewBorder(nil, nil, nil, primary(idioma.T("Buscar"), theme.SearchIcon(), c.search), c.entry), chips)
	return c
}

func (c *catalog) stop() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.turn++
}

func (c *catalog) search() {
	c.stop()
	mine := c.turn
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	q := provider.Query{Text: strings.TrimSpace(c.entry.Text), Topic: c.topic}
	c.put(slim(widget.NewProgressBarInfinite()))
	c.u.async(func() {
		list, err := c.find(ctx, q)
		fyne.Do(func() {
			if mine != c.turn {
				return
			}
			c.results = nil
			switch {
			case err != nil:
				c.put(notice(idioma.T("No se pudo buscar: ")+err.Error(), colRed))
			case len(list) == 0 && c.empty != nil:
				c.put(c.empty(q.Text))
			case len(list) == 0:
				c.put(card(hint(idioma.T("No hay resultados para esta versión. Prueba con otra palabra, mejor en inglés, o en \"Populares\"."))))
			default:
				c.results, c.asked = list, q.Text
				c.show()
			}
		})
	})
}

func (c *catalog) put(o ...fyne.CanvasObject) {
	stopSpin(c.found)
	c.found.Objects = o
	c.fit()
}

// show dibuja otra vez los resultados, con sus botones al dia.
func (c *catalog) show() {
	if len(c.results) == 0 {
		return
	}
	var rows []fyne.CanvasObject
	for _, a := range c.results {
		more := widget.NewButtonWithIcon("", theme.InfoIcon(), func() {
			to := &url.URL{Scheme: "https", Host: "modrinth.com", Path: "/project/" + a.ID}
			if p, err := url.Parse(a.Page); err == nil && a.Page != "" {
				to = p
			}
			if err := c.u.fy.OpenURL(to); err != nil {
				c.u.fail(err)
			}
		})
		about := core.Count(a.Downloads) + idioma.T(" descargas  ·  ") + show(a.Author)
		if a.Pack {
			about = "Modpack  ·  " + about
		}
		if a.Curse {
			about += "  ·  CurseForge"
		}
		if a.ForEveryone() {
			about += idioma.T("  ·  tus amigos también tienen que instalarlo")
		}
		rows = append(rows, container.NewStack(box(colRaised, 10), pad(container.NewBorder(nil, nil, nil, centerV(hbox(8, more, c.action(a))),
			centerV(vbox(2, newLine(readable(a.Title), 14, colText, true), newLine(readable(a.About), 13, colText, false), newLine(about, 12, colDim, false)))), 10, 14)))
	}
	if c.empty != nil && c.asked != "" && !provider.Exact(c.results, c.asked) {
		rows = append(rows, c.empty(c.asked)) // solo hay parecidos
	}
	c.put(rows...)
}

// readable quita las letras que la fuente no tiene, como las chinas.
func readable(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r >= 0x2E80 {
			return -1
		}
		return r
	}, show(s))), " ")
}

// openCatalog enseña el catalogo en un cuadro.
func (u *ui) openCatalog(c *catalog, title, help, done string, extra ...fyne.CanvasObject) *modal {
	scroll := container.NewVScroll(vbox(10, hint(help), c.found))
	c.fit = func() { scroll.Content.Refresh(); scroll.Refresh() }
	var m *modal
	m = u.modal(title, 760, fixedHeight(460, container.NewBorder(c.head, nil, nil, nil, pad(scroll, 10, 0))),
		append(extra, button(done, nil, func() { m.close() }))...)
	m.onClose = c.stop
	c.search()
	return m
}
