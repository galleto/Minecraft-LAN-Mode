package gui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// line es un texto de una linea que se recorta con "…" si no cabe.
type line struct {
	widget.BaseWidget
	full  string
	text  *canvas.Text
	fixed bool // pide todo su ancho en vez de recortarse
}

func newLine(s string, size float32, c color.Color, bold bool) *line {
	l := &line{full: s, text: canvas.NewText(s, c)}
	l.text.TextSize = size + 1 // Nunito es pequeña para su tamaño
	l.text.TextStyle.Bold = bold
	l.ExtendBaseWidget(l)
	return l
}

// tag es un texto corto que nunca se recorta.
func tag(s string, size float32, c color.Color, bold bool) *line {
	l := newLine(s, size, c, bold)
	l.fixed = true
	return l
}

func (l *line) set(s string, c color.Color) {
	if s == l.full && c == l.text.Color {
		return
	}
	l.full, l.text.Color = s, c
	l.Refresh()
}

func (l *line) CreateRenderer() fyne.WidgetRenderer { return &lineRenderer{l} }

type lineRenderer struct{ l *line }

func (r *lineRenderer) Destroy()                     {}
func (r *lineRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.l.text} }

func (r *lineRenderer) measure(s string) fyne.Size {
	return fyne.MeasureText(s, r.l.text.TextSize, r.l.text.TextStyle)
}

func (r *lineRenderer) MinSize() fyne.Size {
	m := r.measure(r.l.full)
	if !r.l.fixed {
		m.Width = min(m.Width, 24)
	}
	return m
}

func (r *lineRenderer) Refresh() { r.Layout(r.l.Size()) }

func (r *lineRenderer) Layout(size fyne.Size) {
	s := r.l.full
	if size.Width > 0 && r.measure(s).Width > size.Width+1 {
		runes := []rune(s)
		lo, hi := 0, len(runes)
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if r.measure(string(runes[:mid])+"…").Width <= size.Width {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		s = string(runes[:lo]) + "…"
	}
	r.l.text.Text = s
	r.l.text.Resize(size)
	r.l.text.Refresh()
}

// press es cualquier cosa que se pulsa: botones grandes, tarjetas, filas y opciones.
// Tambien funciona con el teclado (Tab, Espacio y Enter).
type press struct {
	widget.BaseWidget
	content     fyne.CanvasObject
	tap         func()
	fill, hover color.Color
	stroke      color.Color
	edge        color.Color // borde inferior, como un boton con relieve; nil: plano
	radius      float32
	hint        func(on bool) // al pasar el mouse o llegar con el teclado

	over, down, focus, byMouse, off bool
}

func newPress(content fyne.CanvasObject, tap func()) *press {
	p := &press{content: content, tap: tap, fill: color.Transparent, hover: colHover, radius: 8}
	p.ExtendBaseWidget(p)
	return p
}

func (p *press) setEnabled(on bool) {
	if p.off == on {
		p.off = !on
		p.Refresh()
	}
}

func (p *press) Tapped(*fyne.PointEvent) {
	if !p.off && p.tap != nil {
		p.tap()
	}
}

func (p *press) MouseIn(*desktop.MouseEvent)    { p.over = true; p.Refresh(); p.tell() }
func (p *press) MouseMoved(*desktop.MouseEvent) {}
func (p *press) MouseOut()                      { p.over, p.down = false, false; p.Refresh(); p.tell() }
func (p *press) MouseDown(*desktop.MouseEvent)  { p.down, p.byMouse = true, true; p.Refresh() }
func (p *press) MouseUp(*desktop.MouseEvent)    { p.down = false; p.Refresh() }
func (p *press) FocusGained()                   { p.focus = true; p.Refresh(); p.tell() }
func (p *press) FocusLost()                     { p.focus, p.byMouse = false, false; p.Refresh(); p.tell() }
func (p *press) TypedRune(rune)                 {}
func (p *press) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeySpace, fyne.KeyReturn, fyne.KeyEnter:
		p.Tapped(nil)
	}
}

func (p *press) tell() {
	if p.hint != nil {
		p.hint(p.over || p.focus && !p.byMouse)
	}
}

func (p *press) Cursor() desktop.Cursor {
	if p.off {
		return desktop.DefaultCursor
	}
	return desktop.PointerCursor
}

func (p *press) CreateRenderer() fyne.WidgetRenderer {
	r := &pressRenderer{p: p, edge: canvas.NewRectangle(color.Transparent), face: canvas.NewRectangle(color.Transparent), dim: canvas.NewRectangle(color.Transparent)}
	r.Refresh()
	return r
}

type pressRenderer struct {
	p               *press
	edge, face, dim *canvas.Rectangle
}

const edgeHeight = 5

func (r *pressRenderer) Destroy() {}
func (r *pressRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.edge, r.face, r.p.content, r.dim}
}

func (r *pressRenderer) MinSize() fyne.Size {
	m := r.p.content.MinSize()
	if r.p.edge != nil {
		m.Height += edgeHeight
	}
	return m
}

func (r *pressRenderer) Layout(size fyne.Size) {
	pos, body := fyne.NewPos(0, 0), size
	if r.p.edge != nil {
		body.Height -= edgeHeight
		if r.p.down && !r.p.off {
			pos.Y = edgeHeight - 1
		}
	}
	r.edge.Move(fyne.NewPos(0, edgeHeight))
	r.edge.Resize(body)
	for _, o := range []fyne.CanvasObject{r.face, r.p.content, r.dim} {
		o.Move(pos)
		o.Resize(body)
	}
}

func (r *pressRenderer) Refresh() {
	p := r.p
	r.edge.Hidden = p.edge == nil
	if p.edge != nil {
		r.edge.FillColor = p.edge
	}
	r.face.FillColor = p.fill
	if p.over && !p.off {
		r.face.FillColor = p.hover
	}
	r.face.StrokeColor, r.face.StrokeWidth = p.stroke, 0
	if p.stroke != nil {
		r.face.StrokeWidth = 1.5
	}
	if p.focus && !p.byMouse {
		r.face.StrokeColor, r.face.StrokeWidth = colSky, 2
	}
	r.dim.FillColor = color.Transparent
	if p.off {
		r.dim.FillColor = alpha(colCard, 165)
	}
	for _, o := range []*canvas.Rectangle{r.edge, r.face, r.dim} {
		o.CornerRadius = p.radius
	}
	r.Layout(p.Size())
	for _, o := range []*canvas.Rectangle{r.edge, r.face, r.dim} {
		o.Refresh()
	}
	p.content.Refresh()
}

// bigButton es el boton con relieve de las acciones principales.
//
// btn no va incrustado: Fyne tomaria bigButton por otro control distinto.
type bigButton struct {
	btn   *press
	label *line
	icon  *canvas.Image
	kind  string
}

func newBigButton(width float32, tap func()) *bigButton {
	b := &bigButton{label: tag("", 18, colInk, true), icon: &canvas.Image{FillMode: canvas.ImageFillContain}}
	b.icon.SetMinSize(fyne.NewSize(22, 22))
	space := canvas.NewRectangle(color.Transparent)
	space.SetMinSize(fyne.NewSize(width, 50))
	b.btn = newPress(container.NewStack(space, container.NewCenter(container.NewHBox(b.icon, b.label))), tap)
	b.btn.radius = 10
	return b
}

func (b *bigButton) set(kind, label string, icon fyne.Resource) {
	key := kind + label
	if key == b.kind {
		return
	}
	b.kind = key
	ink := colInk
	name := theme.ColorNameForegroundOnPrimary
	switch kind {
	case "red":
		b.btn.fill, b.btn.hover, b.btn.edge, ink, name = colRedB, rgb(0xDD5145), colRedD, colText, theme.ColorNameForeground
	case "gold":
		b.btn.fill, b.btn.hover, b.btn.edge = colGold, rgb(0xF8C968), colGoldD
	default:
		b.btn.fill, b.btn.hover, b.btn.edge = colGreen, rgb(0x86DA62), colGreenD
	}
	b.icon.Resource = theme.NewColoredResource(icon, name)
	b.label.set(label, ink)
	b.btn.Refresh()
}

// toggle es un interruptor.
type toggle struct {
	widget.BaseWidget
	on, off, focus bool // off: desactivado
	changed        func(bool)
}

func newToggle(on bool, changed func(bool)) *toggle {
	t := &toggle{on: on, changed: changed}
	t.ExtendBaseWidget(t)
	return t
}

func (t *toggle) Tapped(*fyne.PointEvent) {
	if t.off {
		return
	}
	t.on = !t.on
	t.Refresh()
	if t.changed != nil {
		t.changed(t.on)
	}
}

func (t *toggle) FocusGained()   { t.focus = true; t.Refresh() }
func (t *toggle) FocusLost()     { t.focus = false; t.Refresh() }
func (t *toggle) TypedRune(rune) {}
func (t *toggle) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeySpace || k.Name == fyne.KeyReturn {
		t.Tapped(nil)
	}
}
func (t *toggle) Cursor() desktop.Cursor { return desktop.PointerCursor }

func (t *toggle) CreateRenderer() fyne.WidgetRenderer {
	r := &toggleRenderer{t: t, track: canvas.NewRectangle(colRaised), knob: canvas.NewCircle(colText)}
	r.Refresh()
	return r
}

type toggleRenderer struct {
	t     *toggle
	track *canvas.Rectangle
	knob  *canvas.Circle
}

func (r *toggleRenderer) Destroy()                     {}
func (r *toggleRenderer) MinSize() fyne.Size           { return fyne.NewSize(48, 28) }
func (r *toggleRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.track, r.knob} }

func (r *toggleRenderer) Layout(size fyne.Size) {
	y := (size.Height - 26) / 2
	r.track.Move(fyne.NewPos(0, y))
	r.track.Resize(fyne.NewSize(48, 26))
	x := float32(4)
	if r.t.on {
		x = 26
	}
	r.knob.Move(fyne.NewPos(x, y+4))
	r.knob.Resize(fyne.NewSize(18, 18))
}

func (r *toggleRenderer) Refresh() {
	r.track.CornerRadius = 13
	r.track.FillColor, r.knob.FillColor = colLine, colDim
	if r.t.on {
		r.track.FillColor, r.knob.FillColor = colGreen, colInk
	}
	if r.t.off {
		r.track.FillColor, r.knob.FillColor = colRaised, rgb(0x6A756A)
	}
	r.track.StrokeWidth = 0
	if r.t.focus {
		r.track.StrokeColor, r.track.StrokeWidth = colSky, 1.5
	}
	r.Layout(r.t.Size())
	r.track.Refresh()
	r.knob.Refresh()
}

// newSegments muestra las opciones a la vista, sin desplegables.
func newSegments(labels []string, selected int, enabled bool, pick func(int)) fyne.CanvasObject {
	var items []*press
	var texts []*line
	row := container.New(layout.NewCustomPaddedHBoxLayout(4))
	mark := func(sel int) {
		for i, p := range items {
			p.fill, p.hover = color.Transparent, colHover
			c := colDim
			if i == sel {
				p.fill, p.hover, c = colGreen, colGreen, colInk
			}
			texts[i].set(texts[i].full, c)
			p.Refresh()
		}
	}
	for i, l := range labels {
		t := tag(l, 13, colDim, true)
		p := newPress(pad(t, 7, 11), nil)
		p.tap = func() { mark(i); pick(i) }
		p.off = !enabled
		items, texts = append(items, p), append(texts, t)
		row.Add(p)
	}
	mark(selected)
	return container.NewStack(box(colField, 10), pad(row, 4, 4))
}

func box(c color.Color, radius float32) *canvas.Rectangle {
	r := canvas.NewRectangle(c)
	r.CornerRadius = radius
	return r
}

func pad(o fyne.CanvasObject, y, x float32) *fyne.Container {
	return container.New(layout.NewCustomPaddedLayout(y, y, x, x), o)
}

func vbox(gap float32, o ...fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedVBoxLayout(gap), o...)
}

func hbox(gap float32, o ...fyne.CanvasObject) *fyne.Container {
	return container.New(layout.NewCustomPaddedHBoxLayout(gap), o...)
}

func card(o fyne.CanvasObject) *fyne.Container {
	return container.NewStack(box(colCard, 12), pad(o, 16, 18))
}

func section(title string, o ...fyne.CanvasObject) *fyne.Container {
	return card(vbox(14, append([]fyne.CanvasObject{newLine(title, 16, colText, true)}, o...)...))
}

// notice es un aviso con franja de color.
func notice(text string, c color.NRGBA, extra ...fyne.CanvasObject) *fyne.Container {
	stripe := box(c, 2)
	stripe.SetMinSize(fyne.NewSize(4, 4))
	body := vbox(8, append([]fyne.CanvasObject{para(text)}, extra...)...)
	return container.NewStack(box(mix(colCard, c, .13), 10), pad(container.NewBorder(nil, nil, stripe, nil, body), 10, 12))
}

func para(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}

// flush alinea un texto largo con los titulos: Label añade su propio margen.
func flush(l *widget.Label) fyne.CanvasObject { return pad(l, -5, -8) }

func hint(text string) fyne.CanvasObject {
	l := para(text)
	l.SizeName = theme.SizeNameCaptionText
	l.Importance = widget.LowImportance
	return flush(l)
}

// columns reparte el ancho a partes iguales, con la misma altura para todas.
type columns struct{ gap float32 }

func (l columns) MinSize(o []fyne.CanvasObject) fyne.Size {
	var m fyne.Size
	for _, x := range o {
		m = m.Max(x.MinSize())
	}
	return fyne.NewSize(m.Width*float32(len(o))+l.gap*float32(len(o)-1), m.Height)
}

func (l columns) Layout(o []fyne.CanvasObject, s fyne.Size) {
	w := (s.Width - l.gap*float32(len(o)-1)) / float32(len(o))
	for i, x := range o {
		x.Move(fyne.NewPos(float32(i)*(w+l.gap), 0))
		x.Resize(fyne.NewSize(w, s.Height))
	}
}

func dot(c color.Color) (*canvas.Circle, fyne.CanvasObject) {
	d := canvas.NewCircle(c)
	return d, container.NewCenter(container.NewGridWrap(fyne.NewSize(10, 10), d))
}

func centerV(o fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(layout.NewSpacer(), o, layout.NewSpacer())
}

func fixedWidth(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(w, 0))
	return container.NewStack(r, o)
}

// slim es una barra de progreso fina y sin texto.
func slim(o fyne.CanvasObject) fyne.CanvasObject { return container.New(slimLayout{}, o) }

type slimLayout struct{}

func (slimLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(40, 10) }
func (slimLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	o[0].Move(fyne.NewPos(0, 0))
	o[0].Resize(s)
}

func newBar() *widget.ProgressBar {
	b := widget.NewProgressBar()
	b.TextFormatter = func() string { return "" }
	return b
}

// spin muestra u oculta una barra sin fin. Ocultarla no basta: Fyne seguiria
// redibujando la ventana 60 veces por segundo.
func spin(p *widget.ProgressBarInfinite, on bool) {
	if on == p.Running() && on == p.Visible() {
		return
	}
	if on {
		p.Start()
		p.Show()
		return
	}
	p.Stop()
	p.Hide()
}

// stopSpin detiene las barras sin fin de algo que se va a quitar.
func stopSpin(o fyne.CanvasObject) {
	switch x := o.(type) {
	case *widget.ProgressBarInfinite:
		x.Stop()
	case *fyne.Container:
		for _, c := range x.Objects {
			stopSpin(c)
		}
	}
}

// onResize avisa cuando cambia el tamaño de lo que contiene.
type onResize struct{ fn func(fyne.Size) }

func (l onResize) MinSize(o []fyne.CanvasObject) fyne.Size { return o[0].MinSize() }
func (l onResize) Layout(o []fyne.CanvasObject, s fyne.Size) {
	o[0].Move(fyne.NewPos(0, 0))
	o[0].Resize(s)
	l.fn(s)
}

func button(label string, icon fyne.Resource, tap func()) *widget.Button {
	return widget.NewButtonWithIcon(label, icon, tap)
}

func primary(label string, icon fyne.Resource, tap func()) *widget.Button {
	b := button(label, icon, tap)
	b.Importance = widget.HighImportance
	return b
}

func danger(label string, icon fyne.Resource, tap func()) *widget.Button {
	b := button(label, icon, tap)
	b.Importance = widget.DangerImportance
	return b
}
