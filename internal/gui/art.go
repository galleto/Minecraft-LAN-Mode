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

// bitten es la galleta mordida: reportar un problema.
var bitten = []string{
	"................",
	".....aaa....b...",
	"...aabbba.......",
	"..abbbcca.....c.",
	".abbcccccaa.....",
	".abceecccbba....",
	"abbceffccccbaa..",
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

func drawBitten() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	paint(img, 0, 0, bitten, flavors[0].dough)
	return img
}

// siteIcons son los logos de cada sitio, de Simple Icons (CC0), en el crema de la barra.
var siteIcons = map[string]fyne.Resource{
	"Discord": siteIcon("discord", "M20.317 4.3698a19.7913 19.7913 0 0 0 -4.8851 -1.5152 .0741 .0741 0 0 0 -.0785 .0371c-.211 .3753 -.4447 .8648 -.6083 1.2495 -1.8447 -.2762 -3.68 -.2762 -5.4868 0 -.1636 -.3933 -.4058 -.8742 -.6177 -1.2495a.077 .077 0 0 0 -.0785 -.037 19.7363 19.7363 0 0 0 -4.8852 1.515 .0699 .0699 0 0 0 -.0321 .0277C.5334 9.0458 -.319 13.5799 .0992 18.0578a.0824 .0824 0 0 0 .0312 .0561c2.0528 1.5076 4.0413 2.4228 5.9929 3.0294a.0777 .0777 0 0 0 .0842 -.0276c.4616 -.6304 .8731 -1.2952 1.226 -1.9942a.076 .076 0 0 0 -.0416 -.1057c-.6528 -.2476 -1.2743 -.5495 -1.8722 -.8923a.077 .077 0 0 1 -.0076 -.1277c.1258 -.0943 .2517 -.1923 .3718 -.2914a.0743 .0743 0 0 1 .0776 -.0105c3.9278 1.7933 8.18 1.7933 12.0614 0a.0739 .0739 0 0 1 .0785 .0095c.1202 .099 .246 .1981 .3728 .2924a.077 .077 0 0 1 -.0066 .1276 12.2986 12.2986 0 0 1 -1.873 .8914 .0766 .0766 0 0 0 -.0407 .1067c.3604 .698 .7719 1.3628 1.225 1.9932a.076 .076 0 0 0 .0842 .0286c1.961 -.6067 3.9495 -1.5219 6.0023 -3.0294a.077 .077 0 0 0 .0313 -.0552c.5004 -5.177 -.8382 -9.6739 -3.5485 -13.6604a.061 .061 0 0 0 -.0312 -.0286zM8.02 15.3312c-1.1825 0 -2.1569 -1.0857 -2.1569 -2.419 0 -1.3332 .9555 -2.4189 2.157 -2.4189 1.2108 0 2.1757 1.0952 2.1568 2.419 0 1.3332 -.9555 2.4189 -2.1569 2.4189zm7.9748 0c-1.1825 0 -2.1569 -1.0857 -2.1569 -2.419 0 -1.3332 .9554 -2.4189 2.1569 -2.4189 1.2108 0 2.1757 1.0952 2.1568 2.419 0 1.3332 -.946 2.4189 -2.1568 2.4189Z"),
	"GitHub":  siteIcon("github", "M12 .297c-6.63 0 -12 5.373 -12 12 0 5.303 3.438 9.8 8.205 11.385 .6 .113 .82 -.258 .82 -.577 0 -.285 -.01 -1.04 -.015 -2.04 -3.338 .724 -4.042 -1.61 -4.042 -1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087 -.744 .084 -.729 .084 -.729 1.205 .084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495 .998 .108 -.776 .417 -1.305 .76 -1.605 -2.665 -.3 -5.466 -1.332 -5.466 -5.93 0 -1.31 .465 -2.38 1.235 -3.22 -.135 -.303 -.54 -1.523 .105 -3.176 0 0 1.005 -.322 3.3 1.23 .96 -.267 1.98 -.399 3 -.405 1.02 .006 2.04 .138 3 .405 2.28 -1.552 3.285 -1.23 3.285 -1.23 .645 1.653 .24 2.873 .12 3.176 .765 .84 1.23 1.91 1.23 3.22 0 4.61 -2.805 5.625 -5.475 5.92 .42 .36 .81 1.096 .81 2.22 0 1.606 -.015 2.896 -.015 3.286 0 .315 .21 .69 .825 .57C20.565 22.092 24 17.592 24 12.297c0 -6.627 -5.373 -12 -12 -12"),
}

func siteIcon(name, path string) fyne.Resource {
	return fyne.NewStaticResource(name+".svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#DCC7A4" d="`+path+`"/></svg>`))
}
