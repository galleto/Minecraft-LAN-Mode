package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// Los colores de Minecraft: § y una letra o numero. Aqui se escriben con &, que si esta
// en el teclado.
var (
	gameColors = map[rune]uint32{'0': 0x000000, '1': 0x0000AA, '2': 0x00AA00, '3': 0x00AAAA, '4': 0xAA0000, '5': 0xAA00AA, '6': 0xFFAA00, '7': 0xAAAAAA,
		'8': 0x555555, '9': 0x5555FF, 'a': 0x55FF55, 'b': 0x55FFFF, 'c': 0xFF5555, 'd': 0xFF55FF, 'e': 0xFFFF55, 'f': 0xFFFFFF}
	typedCode = regexp.MustCompile(`&([0-9a-fk-or])`)
)

func toGame(s string) string  { return typedCode.ReplaceAllString(s, "§$1") }
func toTyped(s string) string { return strings.ReplaceAll(s, "§", "&") }

type span struct {
	text  string
	color color.NRGBA
	bold  bool
}

// spans separa un mensaje por colores, como lo hace el juego.
func spans(s string) []span {
	grey := rgb(gameColors['7'])
	now := span{color: grey}
	var out []span
	flush := func() {
		if now.text != "" {
			out = append(out, now)
		}
		now.text = ""
	}
	code := false
	for _, r := range s {
		switch {
		case code:
			code = false
			if c, ok := gameColors[r]; ok {
				flush()
				now.color, now.bold = rgb(c), false
			} else if r == 'l' {
				flush()
				now.bold = true
			} else if r == 'r' {
				flush()
				now.color, now.bold = grey, false
			}
		case r == '§':
			code = true
		default:
			now.text += string(r)
		}
	}
	flush()
	return out
}

// preview es la fila del servidor en la lista de Minecraft.
type preview struct {
	root  *fyne.Container
	pic   *fyne.Container
	name  *line
	count *line
	rows  *fyne.Container
	key   string
}

func newPreview() *preview {
	p := &preview{pic: container.NewStack(), name: newLine("", 15, rgb(0xFFFFFF), false), count: tag("", 14, rgb(gameColors['7']), false), rows: container.NewVBox()}
	bars := container.New(barsLayout{})
	for range 5 {
		bars.Add(canvas.NewRectangle(rgb(0x55FF55)))
	}
	row := container.NewBorder(nil, nil, container.NewCenter(p.pic), nil,
		pad(vbox(2, container.NewBorder(nil, nil, nil, hbox(8, p.count, container.NewCenter(bars)), p.name), p.rows), 2, 10))
	frame := box(rgb(0x101010), 4)
	frame.StrokeColor, frame.StrokeWidth = rgb(0x8A8A8A), 1
	p.root = container.NewStack(frame, pad(row, 6, 6))
	return p
}

type barsLayout struct{}

func (barsLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(20, 14) }
func (barsLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	for i, b := range o {
		h := float32(4 + i*2)
		b.Move(fyne.NewPos(float32(i)*4, s.Height-h))
		b.Resize(fyne.NewSize(3, h))
	}
}

func (p *preview) set(set core.Settings, icon []byte) {
	key := set.Name + "\x00" + set.MOTD + "\x00" + strconv.Itoa(set.MaxPlayers) + "\x00" + string(icon)
	if key == p.key {
		return
	}
	p.key = key
	p.name.set(show(set.Name), rgb(0xFFFFFF))
	p.count.set("0/"+strconv.Itoa(max(0, set.MaxPlayers)), rgb(gameColors['7']))
	motd := set.MOTD
	if motd == "" {
		motd = set.Name
	}
	lines := strings.SplitN(motd, "\n", 3)
	p.rows.Objects = nil
	for i := range 2 {
		row := hbox(0)
		if i < len(lines) {
			for _, s := range spans(lines[i]) {
				row.Add(tag(s.text, 14, s.color, s.bold))
			}
		}
		if len(row.Objects) == 0 {
			row.Add(tag(" ", 14, colDim, false))
		}
		p.rows.Add(container.New(clipLayout{}, row))
	}
	pic := canvas.NewImageFromImage(emptyIcon())
	if img, err := png.Decode(bytes.NewReader(icon)); err == nil {
		pic = canvas.NewImageFromImage(img)
	}
	pic.ScaleMode = canvas.ImageScalePixels
	pic.SetMinSize(fyne.NewSize(64, 64))
	p.pic.Objects = []fyne.CanvasObject{pic}
	p.root.Refresh()
}

// clipLayout deja que el contenido sea mas ancho que el sitio, sin pedir mas.
type clipLayout struct{}

func (clipLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(10, o[0].MinSize().Height)
}
func (clipLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	o[0].Move(fyne.NewPos(0, 0))
	o[0].Resize(fyne.NewSize(max(s.Width, o[0].MinSize().Width), s.Height))
}

// emptyIcon imita el que pone Minecraft cuando no hay ninguno.
func emptyIcon() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetNRGBA(x, y, mix(rgb(0x6E6E6E), rgb(0x3C3C3C), noise(7, x, y)))
		}
	}
	return img
}

// look son los controles del aspecto del servidor, con la vista previa. pick guarda un
// icono nuevo; con nil lo quita.
func (f form) look(u *ui, p *preview, icon []byte, pick func([]byte)) fyne.CanvasObject {
	entry := widget.NewMultiLineEntry()
	entry.SetMinRowsVisible(2)
	entry.SetPlaceHolder(idioma.T("Vacío: el nombre del servidor"))
	entry.SetText(toTyped(f.set.MOTD))
	entry.OnChanged = func(s string) { f.set.MOTD = toGame(s); f.changed() }
	if !f.enabled {
		entry.Disable()
	}
	colors := hbox(4)
	for _, r := range "fe6cdba9" {
		b := newPress(fixedWidth(20, fixedHeight(20, vbox(0))), func() {
			entry.SetText(entry.Text + "&" + string(r))
			u.win.Canvas().Focus(entry)
			entry.CursorRow = strings.Count(entry.Text, "\n")
			entry.CursorColumn = len([]rune(entry.Text))
			entry.Refresh()
		})
		b.fill, b.hover, b.radius, b.off = rgb(gameColors[r]), rgb(gameColors[r]), 5, !f.enabled
		colors.Add(b)
	}
	choose := button(idioma.T("Elegir icono"), theme.FileImageIcon(), func() {
		u.pickPath(idioma.T("Icono del servidor"), idioma.T("Elige una imagen PNG o JPG. Se recorta al centro."), world.KindImage, func(path string) {
			b, err := core.ReadIcon(path)
			if err != nil {
				u.fail(err)
				return
			}
			pick(b)
		})
	})
	pics := hbox(8, choose)
	if len(icon) > 0 {
		pics.Add(button(idioma.T("Quitar"), nil, func() { pick(nil) }))
	}
	return card(vbox(12, newLine(idioma.T("Así lo verán tus amigos"), 16, colText, true), p.root,
		hint(idioma.T("Es una vista aproximada de Multijugador. El nombre de arriba lo pone cada quien al agregar el servidor; el mensaje y el icono son los tuyos.")),
		vbox(4, container.NewBorder(nil, nil, nil, colors, centerV(newLine(idioma.T("Mensaje, hasta dos líneas. Los colores se aplican a lo que sigue"), 13, colDim, false))), entry),
		container.NewHBox(pics)))
}
