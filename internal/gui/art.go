package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

// cookie es el logo: un dibujo propio de 16x16. Cada letra es un color de dough.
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

var dough = map[rune]color.NRGBA{
	'a': rgb(0xC98343), 'b': rgb(0xDB9450), 'c': rgb(0xECAA66), 'd': rgb(0x8A5228), 'e': rgb(0x6B3F22), 'f': rgb(0x46260F),
}

func drawCookie() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y, row := range cookie {
		for x, r := range row {
			if c, ok := dough[r]; ok {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

func logo(size float32) *canvas.Image {
	i := canvas.NewImageFromImage(drawCookie())
	i.ScaleMode = canvas.ImageScalePixels
	i.SetMinSize(fyne.NewSize(size, size))
	return i
}

// appIcon es la galleta, ampliada sin difuminar los pixeles.
var appIcon = func() fyne.Resource {
	const k = 16
	src := drawCookie()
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
