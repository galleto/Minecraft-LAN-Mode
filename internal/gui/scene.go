package gui

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
)

const cell = 6 // puntos de pantalla por cada pixel del paisaje

// scene es el paisaje de la cabecera. Cada servidor tiene el suyo, y la hora del dia
// dice su estado: noche apagado, amanecer iniciando, dia en linea.
type scene struct {
	widget.BaseWidget
	seed uint32
	mood mood
	img  *canvas.Image
	cols int
	rows int
}

type mood int

const (
	night mood = iota
	dawn
	day
	storm
)

func newScene(id string) *scene {
	h := fnv.New32a()
	h.Write([]byte(id))
	s := &scene{seed: h.Sum32(), img: &canvas.Image{FillMode: canvas.ImageFillStretch, ScaleMode: canvas.ImageScalePixels, CornerRadius: 14}}
	s.ExtendBaseWidget(s)
	return s
}

func moodOf(v core.Snapshot) mood {
	switch {
	case v.State == core.Running:
		return day
	case v.State != core.Stopped:
		return dawn
	case v.Err != nil:
		return storm
	}
	return night
}

func (s *scene) set(m mood) {
	if m != s.mood {
		s.mood = m
		s.paint()
	}
}

func (s *scene) paint() {
	if s.cols > 0 && s.rows > 0 {
		s.img.Image = drawScene(s.cols, s.rows, s.seed, s.mood)
		s.img.Refresh()
	}
}

func (s *scene) CreateRenderer() fyne.WidgetRenderer { return &sceneRenderer{s} }

type sceneRenderer struct{ s *scene }

func (r *sceneRenderer) Destroy()                     {}
func (r *sceneRenderer) Refresh()                     {}
func (r *sceneRenderer) MinSize() fyne.Size           { return fyne.NewSize(10, 10) }
func (r *sceneRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.s.img} }

func (r *sceneRenderer) Layout(size fyne.Size) {
	r.s.img.Resize(size)
	cols, rows := int(size.Width/cell+.5), int(size.Height/cell+.5)
	if cols != r.s.cols || rows != r.s.rows {
		r.s.cols, r.s.rows = cols, rows
		r.s.paint()
	}
}

type palette struct{ top, low, far, grass, grassD, dirt, dirtD, leaf, orb color.NRGBA }

var palettes = map[mood]palette{
	night: {rgb(0x0F1626), rgb(0x24304A), rgb(0x1D2B38), rgb(0x2F5136), rgb(0x26432D), rgb(0x382C25), rgb(0x2F251F), rgb(0x1F3B28), rgb(0xE6E9D8)},
	dawn:  {rgb(0x4B4272), rgb(0xF0A15E), rgb(0x73506B), rgb(0x638B3C), rgb(0x527632), rgb(0x654634), rgb(0x573C2C), rgb(0x41652F), rgb(0xFFE3A1)},
	day:   {rgb(0x3F8FD0), rgb(0xA9DBF2), rgb(0x6EAF9C), rgb(0x74C850), rgb(0x60AD40), rgb(0x8A6143), rgb(0x785339), rgb(0x3F8A35), rgb(0xFFF1A8)},
	storm: {rgb(0x33232C), rgb(0x6A3B3D), rgb(0x452C33), rgb(0x5A5A38), rgb(0x4B4B2F), rgb(0x49342B), rgb(0x3E2C24), rgb(0x3B4129), rgb(0xD98A78)},
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

// noise da un numero fijo de 0 a 1 para cada punto.
func noise(seed uint32, x, y int) float64 {
	h := seed ^ uint32(x)*374761393 ^ uint32(y)*668265263
	h = (h ^ h>>13) * 1274126177
	return float64((h^h>>16)&0xffff) / 0xffff
}

func drawScene(w, h int, seed uint32, m mood) *image.NRGBA {
	p := palettes[m]
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	phase := float64(seed%1000) / 40
	hill := func(x int, base, amp, freq float64) int {
		v := math.Sin(float64(x)*freq+phase) + .5*math.Sin(float64(x)*freq*2.3+phase*1.7)
		return int(float64(h) * (base - amp*v))
	}
	for y := range h {
		sky := mix(p.top, p.low, math.Min(1, math.Floor(float64(y)/float64(h)*7)/5))
		for x := range w {
			img.SetNRGBA(x, y, sky)
			if m == night && y < h/2 && noise(seed, x, y) > .985 {
				img.SetNRGBA(x, y, mix(sky, p.orb, .7))
			}
		}
	}
	// Sol o luna, cuadrados, como corresponde.
	ox, oy := w*62/100, h/6
	if m == dawn {
		oy = h * 2 / 5
	}
	fill := func(x0, y0, bw, bh int, c color.NRGBA) {
		for y := max(0, y0); y < min(h, y0+bh); y++ {
			for x := max(0, x0); x < min(w, x0+bw); x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	fill(ox, oy, 4, 4, p.orb)
	if m == day || m == storm {
		cloud := mix(p.low, rgb(0xFFFFFF), .75)
		if m == storm {
			cloud = mix(p.low, p.top, .5)
		}
		for i := range w/28 + 1 {
			x := i*28 + int(noise(seed, i, 1)*14)
			y := 2 + int(noise(seed, i, 2)*float64(h)/5)
			n := 6 + int(noise(seed, i, 3)*5)
			fill(x, y+1, n, 2, cloud)
			fill(x+2, y, n-4, 1, cloud)
		}
	}
	for x := range w {
		for y := max(0, hill(x, .62, .10, .05)); y < h; y++ {
			img.SetNRGBA(x, y, p.far)
		}
	}
	for x := range w {
		top := hill(x, .78, .06, .085)
		for y := max(0, top); y < h; y++ {
			c, r := p.dirt, noise(seed, x, y)
			switch {
			case y == top || y == top+1 && r > .35:
				if c = p.grass; r > .6 {
					c = p.grassD
				}
			case r > .7:
				c = p.dirtD
			}
			img.SetNRGBA(x, y, c)
		}
		if x%9 == 4 && noise(seed, x, 9) > .55 { // arboles
			fill(x, top-2, 1, 2, p.dirtD)
			fill(x-1, top-4, 3, 2, p.leaf)
			fill(x, top-5, 1, 1, p.leaf)
		}
	}
	// Sombra a la izquierda para que se lea el nombre.
	for x := range w {
		t := .62 * math.Max(0, 1-float64(x)/(float64(w)*.6))
		for y := range h {
			img.SetNRGBA(x, y, mix(img.NRGBAAt(x, y), rgb(0x0B0F0B), t))
		}
	}
	return img
}

// drawIcon es el icono de la app: un bloque de tierra con hierba y señal de red.
func drawIcon() *image.NRGBA {
	const n = 16
	p := palettes[day]
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			if (x == 0 || x == n-1) && (y == 0 || y == n-1) {
				continue
			}
			c, r := p.dirt, noise(7, x, y)
			switch {
			case y < 4 || y == 4 && r > .4 || y == 5 && r > .8:
				if c = p.grass; r > .55 {
					c = p.grassD
				}
			case r > .65:
				c = p.dirtD
			}
			img.SetNRGBA(x, y, c)
		}
	}
	for y, row := range []string{"..######..", ".#......#.", "#..####..#", "..#....#..", "....##....", "....##...."} {
		for x, r := range row {
			if r == '#' {
				img.SetNRGBA(x+3, y+7, rgb(0xFFFFFF))
			}
		}
	}
	return img
}

var appIcon = func() fyne.Resource {
	const k = 16
	src := drawIcon()
	big := image.NewNRGBA(image.Rect(0, 0, 16*k, 16*k))
	for y := range 16 * k {
		for x := range 16 * k {
			big.SetNRGBA(x, y, src.NRGBAAt(x/k, y/k))
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, big); err != nil {
		panic(err)
	}
	return fyne.NewStaticResource("icono.png", b.Bytes())
}()
