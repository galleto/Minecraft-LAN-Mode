package gui

import "fyne.io/fyne/v2"

// fitSize es el tamaño al abrir: pequeño, y siempre con margen dentro de la zona libre
// de la pantalla (cero si no se conoce) para que la barra del titulo no quede fuera.
func fitSize(area fyne.Size) fyne.Size {
	s := fyne.NewSize(980, 660)
	if area.Width > 0 && area.Height > 0 {
		s.Width = min(s.Width, area.Width-40)
		s.Height = min(s.Height, area.Height-70) // la barra del titulo va aparte
	}
	return s
}
