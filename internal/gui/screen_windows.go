package gui

import (
	"unsafe"

	"fyne.io/fyne/v2"
	"golang.org/x/sys/windows"
)

// screenArea es la pantalla sin la barra de tareas, descontada la escala de Windows
// (125 %, 150 %...), que es como mide Fyne.
func screenArea() fyne.Size {
	user := windows.NewLazySystemDLL("user32.dll")
	const getWorkArea = 0x30
	var r windows.Rect
	if ok, _, _ := user.NewProc("SystemParametersInfoW").Call(getWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0); ok == 0 {
		return fyne.Size{}
	}
	scale := float32(1)
	if p := user.NewProc("GetDpiForSystem"); p.Find() == nil { // desde Windows 10
		if dpi, _, _ := p.Call(); dpi > 0 {
			scale = float32(dpi) / 96
		}
	}
	return fyne.NewSize(float32(r.Right-r.Left)/scale, float32(r.Bottom-r.Top)/scale)
}
