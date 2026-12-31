package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// placePage es el primer paso: elegir si se juega en casa o a distancia.
func (c *createPage) placePage() fyne.CanvasObject {
	title := idioma.T("Nuevo servidor")
	if len(c.u.app.Servers()) == 0 {
		title = idioma.T("Crea tu primer servidor")
	}
	local := placeCard(logo(96), idioma.T(core.PlaceLocal), idioma.T(core.LocalHelp), "", func() { c.place(true) })
	local.stroke = colGreen
	remote := placeCard(pixels(drawRemote(), 96), idioma.T(core.PlaceRemote), idioma.T(core.RemoteHelp), idioma.T(core.RemoteSoon),
		c.placeFar)
	return container.NewVScroll(vbox(16,
		pad(vbox(2, newLine(title, 27, colCream, true), newLine(idioma.T(core.PlaceAsk), 14, colCreamD, false)), 4, 2),
		pad(container.New(columns{16}, local, remote), 1, 1), c.u.tryCard()))
}

// place pasa al formulario, o vuelve a la eleccion sin perder lo escrito.
func (c *createPage) place(chosen bool) {
	if c.set.Remote {
		c.set.Remote = false
	}
	c.placed = chosen
	c.build()
}

// placeFar pasa al formulario de un servidor a distancia.
func (c *createPage) placeFar() {
	c.placed = true
	c.set.Remote, c.set.Whitelist = true, true
	c.setEdition(c.bedrock && c.pure(), false)
}

// placeMark dice en la lista si un servidor es local o a distancia, con el mismo dibujo que al elegirlo.
func placeMark(far bool) fyne.CanvasObject {
	art, name := logo(22), core.MarkLocal
	if far {
		art, name = pixels(drawRemote(), 22), idioma.T(core.MarkRemote)
	}
	return container.NewCenter(vbox(1, container.NewCenter(art), container.NewCenter(tag(name, 10, colCreamD, false))))
}

func placeCard(art *canvas.Image, title, help, badge string, tap func()) *press {
	room := canvas.NewRectangle(color.Transparent) // cuatro lineas: al estrechar la ventana el texto crece
	room.SetMinSize(fyne.NewSize(0, 100))
	body := container.NewStack(pad(vbox(10, pad(container.NewCenter(art), 14, 0), tag(title, 19, colText, true), pad(container.NewStack(room, para(help)), -6, -8)), 18, 20))
	if badge != "" { // en la esquina, para no ensanchar la tarjeta
		label := container.NewStack(box(alpha(colGold, 45), 8), pad(tag(badge, 12, colGold, true), 3, 9))
		body.Add(pad(container.NewVBox(container.NewHBox(layout.NewSpacer(), label)), 10, 10))
	}
	p := newPress(body, tap)
	p.fill, p.hover, p.radius, p.stroke = colCard, colRaised, 14, color.Color(colLine)
	return p
}
