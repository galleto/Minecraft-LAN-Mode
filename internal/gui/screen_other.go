//go:build !windows

package gui

import "fyne.io/fyne/v2"

func screenArea() fyne.Size { return fyne.Size{} }
