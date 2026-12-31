package core

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Minecraft solo acepta un PNG de 64x64 con este nombre.
const (
	iconFile = "server-icon.png"
	iconSize = 64
)

// ReadIcon recorta al centro una imagen del usuario y la deja como la pide Minecraft.
func ReadIcon(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	bad := errors.New(idioma.T("no se puede usar esa imagen: tiene que ser PNG, JPG o GIF"))
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, bad
	}
	if c.Width < 1 || c.Height < 1 || c.Width*c.Height > 64_000_000 {
		return nil, errors.New(idioma.T("esa imagen es demasiado grande"))
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, bad
	}
	var out bytes.Buffer
	err = png.Encode(&out, shrink(img))
	return out.Bytes(), err
}

// shrink promedia los pixeles de cada cuadro.
func shrink(img image.Image) image.Image {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	out := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := range iconSize {
		for x := range iconSize {
			var r, g, bl, a, n uint64
			fromX, toX := x*side/iconSize, max(x*side/iconSize+1, (x+1)*side/iconSize)
			fromY, toY := y*side/iconSize, max(y*side/iconSize+1, (y+1)*side/iconSize)
			for sy := fromY; sy < toY; sy++ {
				for sx := fromX; sx < toX; sx++ {
					cr, cg, cb, ca := img.At(x0+sx, y0+sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			out.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return out
}

// Icon es el icono del servidor, o nil si no tiene.
func (s *Server) Icon() []byte {
	b, err := os.ReadFile(filepath.Join(s.dir, iconFile))
	if err != nil {
		return nil
	}
	return b
}

// SetIcon guarda un icono de ReadIcon; con nil lo quita. Se ve al iniciar de nuevo.
func (s *Server) SetIcon(b []byte) error {
	path := filepath.Join(s.dir, iconFile)
	if len(b) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return config.WriteAtomic(path, b)
}
