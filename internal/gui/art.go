package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// cookie es el logo: un dibujo propio de 16x16. Cada letra es un color del sabor.
var cookie = []string{
	"................",
	".....aaaaaa.....",
	"...aabbbbbbaa...",
	"..abbbccbbbbba..",
	".abbcccccbeebbd.",
	".abceecccbffbbd.",
	"abbceffcccccccbd",
	"abccffccccceccbd",
	"abcccccceecccccd",
	"abbccccceffccbbd",
	".bbceccccfcccbd.",
	".dbbffccccccebd.",
	"..dbbcccecbbfd..",
	"...ddbbbffbdd...",
	".....dddddd.....",
	"................",
}

type inks map[rune]color.NRGBA

// dough: borde, masa, brillo, sombra, chispa y sombra de la chispa.
func dough(a, b, c, d, e, f uint32) inks {
	return inks{'a': rgb(a), 'b': rgb(b), 'c': rgb(c), 'd': rgb(d), 'e': rgb(e), 'f': rgb(f)}
}

// flavor es la misma galleta con otros colores. Al mostrarla va siempre con su nombre:
// no todo el mundo distingue los colores.
type flavor struct {
	name  string
	dough inks
}

// flavors: la primera es el logo.
var flavors = []flavor{
	{"Clásica", dough(0xC98343, 0xDB9450, 0xECAA66, 0x8A5228, 0x6B3F22, 0x46260F)},
	{"Chocolate", dough(0x5A3520, 0x6B4128, 0x85553A, 0x3C2213, 0xF3E3C3, 0xCDB78E)},
	{"Fresa", dough(0xDC6F88, 0xF08AA0, 0xF9AEBE, 0xA8455E, 0xFFF3DD, 0xE8C9A8)},
	{"Matcha", dough(0x84AB45, 0x9CC45A, 0xB8DA7E, 0x587A2A, 0xF3F0D8, 0xCFCB9F)},
	{"Red velvet", dough(0x962C2C, 0xB23A3A, 0xCB5656, 0x661A1C, 0xFFF3DD, 0xE3C3A4)},
	{"Mora azul", dough(0x6577C0, 0x7C8FD6, 0x9DADE8, 0x414F92, 0x2E2A63, 0x1C1942)},
	{"Limón", dough(0xD9B62E, 0xF0D048, 0xFBE583, 0x9C7E17, 0xFFFBE3, 0xDDCF94)},
	{"Menta con chocolate", dough(0x5DBFA2, 0x7AD6BA, 0xA3EAD4, 0x35836C, 0x4A2B1A, 0x2E190E)},
	{"Uva", dough(0x8A55B8, 0xA36DD1, 0xC092E8, 0x5B3183, 0xF6E9FF, 0xCDB4E0)},
}

// rack es un servidor pequeño, para ponerlo junto a la galleta.
var rack = []string{
	"hhhhhhhhhhhh",
	"hmvmvmmmkkkd",
	"hmmmmmmmmmmd",
	"dddddddddddd",
}

var metal = inks{'h': rgb(0x9AA69E), 'm': rgb(0x66726A), 'd': rgb(0x3B453F), 'k': rgb(0x2A322D), 'v': rgb(0x7BE05A)}

func paint(img *image.NRGBA, x0, y0 int, rows []string, colors inks) {
	for y, row := range rows {
		for x, r := range row {
			if c, ok := colors[r]; ok {
				img.SetNRGBA(x0+x, y0+y, c)
			}
		}
	}
}

func drawCookie(f flavor) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	paint(img, 0, 0, cookie, f.dough)
	return img
}

// drawRemote es el icono de jugar a distancia: la galleta junto a tres bloques de servidor.
func drawRemote() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 29, 16))
	paint(img, 0, 0, cookie, flavors[0].dough)
	for i := range 3 {
		paint(img, 17, 1+i*5, rack, metal)
	}
	return img
}

// pixels muestra un dibujo a la altura pedida, sin difuminarlo.
func pixels(img image.Image, height float32) *canvas.Image {
	i, b := canvas.NewImageFromImage(img), img.Bounds()
	i.ScaleMode = canvas.ImageScalePixels
	i.SetMinSize(fyne.NewSize(height*float32(b.Dx())/float32(b.Dy()), height))
	return i
}

func logo(size float32) *canvas.Image { return pixels(drawCookie(flavors[0]), size) }

// Una galleta para cada forma de jugar. Los toppings van encima de la misma galleta.
//
//	normal    con chispas, la de siempre
//	plugins   glaseada con granillo de colores: algo por encima, la galleta es la misma
//	mods      de chocolate con gemas: cambia por dentro
//	both      mitad y mitad
//	pack      una torre de galletas ya armada
var glaze = []string{
	"................",
	"................",
	"......pppp......",
	"....pprpppyp....",
	"...pppppppppp...",
	"..ppypppgpppbp..",
	"..ppppppppppPp..",
	"..prpppbppppPp..",
	"..ppppppppypPp..",
	"..ppgpppppppPp..",
	"..Pppppyppgppp..",
	"...PpbppppppP...",
	"....PPpppprP....",
	"......PPPP......",
	"................",
	"................",
}

var gems = []string{
	"................",
	"................",
	"......ww........",
	".....wcCc.......",
	"......cC...mM...",
	"...........MM...",
	"..mM............",
	"..MM....wc......",
	".......wccC.....",
	".......cCCc..aA.",
	"........cC...AA.",
	"...aA...........",
	"...AA.....m.....",
	".........mM.....",
	"................",
	"................",
}

var tower = []string{
	"................",
	"....aaaaaaaa....",
	"...abbccecbba...",
	"...dbbebbbbbd...",
	"....dddddddd....",
	"...hhhhhhhhhh...",
	"..hiiiiihiiiih..",
	"..jiihiiiiiiij..",
	"...jjjjjjjjjj...",
	"..aaaaaaaaaaaa..",
	".abbcecccbbebba.",
	".dbbbbbebbbbbbd.",
	"..dddddddddddd..",
	"................",
	"................",
	"................",
}

var toppings = inks{
	'p': rgb(0xF7A8C4), 'P': rgb(0xDB7FA0), 'r': rgb(0xE5484D), 'y': rgb(0xFFE066), 'g': rgb(0x5CC46A), 'b': rgb(0x4C8DEB),
	'w': rgb(0xE6FFFF), 'c': rgb(0x6FE8E4), 'C': rgb(0x2BB3B8), 'm': rgb(0x7DF08E), 'M': rgb(0x2FA84F), 'a': rgb(0xD3A2FF), 'A': rgb(0x9156D6),
}

func drawStyle(id string) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	plain := make([]string, len(cookie)) // sin chispas, para que se vean las gemas
	for i, row := range cookie {
		plain[i] = strings.NewReplacer("e", "b", "f", "c").Replace(row)
	}
	half := func(rows []string) (out []string) {
		for _, r := range rows {
			out = append(out, "........"+r[8:])
		}
		return
	}
	switch id {
	case "plugins":
		paint(img, 0, 0, cookie, flavors[0].dough)
		paint(img, 0, 0, glaze, toppings)
	case "mods":
		paint(img, 0, 0, plain, flavors[1].dough)
		paint(img, 0, 0, gems, toppings)
	case "both":
		paint(img, 0, 0, cookie, flavors[0].dough)
		paint(img, 0, 0, glaze, toppings)
		paint(img, 0, 0, half(plain), flavors[1].dough)
		paint(img, 0, 0, half(gems), toppings)
	case "pack":
		colors := inks{'h': rgb(0x5A3520), 'i': rgb(0x85553A), 'j': rgb(0x3C2213)}
		for k, v := range flavors[0].dough {
			colors[k] = v
		}
		paint(img, 0, 1, tower, colors)
	default:
		return drawCookie(flavors[0])
	}
	return img
}

// secretLogo es el logo de la barra: cada clic cambia de sabor hasta volver al original.
func secretLogo(size float32, under *line) *press {
	img, now := logo(size), 0
	p := newPress(img, nil)
	p.tap = func() {
		now = (now + 1) % len(flavors)
		img.Image = drawCookie(flavors[now])
		img.Refresh()
		under.set(idioma.T(flavors[now].name), colGold)
		visible(under, now != 0)
	}
	return p
}

// appIcon es la galleta, ampliada sin difuminar los pixeles.
var appIcon = func() fyne.Resource {
	const k = 16
	src := drawCookie(flavors[0])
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

// phoneIcon es un dibujo propio: Fyne no trae ninguno de celular.
var phoneIcon = fyne.NewStaticResource("celular.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><path d="M8 1h8a2 2 0 0 1 2 2v18a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2V3a2 2 0 0 1 2-2zM8 4v14h8V4zM11 19.5v1.5h2v-1.5z"/></svg>`))
