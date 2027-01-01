// Package gui es la ventana de escritorio, hecha con Fyne. Usa la misma logica que
// la terminal (internal/core).
package gui

import (
	_ "embed"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/galleto/CraftEnCasa/internal/core"
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

func alpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

var (
	colField  = rgb(0x121612) // campos de texto
	colSide   = rgb(0x121612) // barra lateral
	colBack   = rgb(0x191E19)
	colCream  = rgb(0xFFF3DD) // titulos sobre el fondo
	colCreamD = rgb(0xDCC7A4)
	colCard   = rgb(0x222822)
	colRaised = rgb(0x2D352D)
	colHover  = rgb(0x384238)
	colLine   = rgb(0x3A443A)
	colText   = rgb(0xEEF3EA)
	colDim    = rgb(0xA3AFA0)
	colGreen  = rgb(0x74C850)
	colGreenD = rgb(0x47862F)
	colInk    = rgb(0x10190C) // texto sobre verde o dorado
	colRed    = rgb(0xF0695C)
	colRedB   = rgb(0xCB4337) // fondo de botones rojos
	colRedD   = rgb(0x8A2A22)
	colGold   = rgb(0xF0B849)
	colGoldD  = rgb(0x9A7020)
	colSky    = rgb(0x86C3EC)
)

// Nunito, con licencia libre SIL OFL (fuentes/OFL.txt).
var (
	//go:embed fuentes/Nunito-Regular.ttf
	regularTTF []byte
	//go:embed fuentes/Nunito-Bold.ttf
	boldTTF []byte

	regularFont = fyne.NewStaticResource("Nunito-Regular.ttf", regularTTF)
	boldFont    = fyne.NewStaticResource("Nunito-Bold.ttf", boldTTF)
)

type lanTheme struct{}

func (lanTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colSide
	case theme.ColorNameForeground:
		return colText
	case theme.ColorNamePrimary, theme.ColorNameSuccess:
		return colGreen
	case theme.ColorNameForegroundOnPrimary, theme.ColorNameForegroundOnSuccess, theme.ColorNameForegroundOnWarning:
		return colInk
	case theme.ColorNameHyperlink:
		return colSky
	case theme.ColorNameButton:
		return colRaised
	case theme.ColorNameHover:
		return color.NRGBA{255, 255, 255, 18}
	case theme.ColorNamePressed:
		return color.NRGBA{255, 255, 255, 36}
	case theme.ColorNameFocus, theme.ColorNameSelection:
		return alpha(colGreen, 70)
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return rgb(0x97A393)
	case theme.ColorNameDisabledButton:
		return colCard
	case theme.ColorNameInputBackground:
		return colField
	case theme.ColorNameInputBorder, theme.ColorNameSeparator:
		return colLine
	case theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return rgb(0x262D26)
	case theme.ColorNameError:
		return colRed
	case theme.ColorNameWarning:
		return colGold
	case theme.ColorNameShadow:
		return color.NRGBA{0, 0, 0, 130}
	case theme.ColorNameScrollBar:
		return alpha(colDim, 120)
	}
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}

func (lanTheme) Font(s fyne.TextStyle) fyne.Resource {
	switch {
	case s.Monospace || s.Symbol || s.Italic:
		return theme.DefaultTheme().Font(s)
	case s.Bold:
		return boldFont
	}
	return regularFont
}

func (lanTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }

func (lanTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameText:
		return 15
	case theme.SizeNameCaptionText:
		return 13
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius, theme.SizeNameButtonRadius:
		return 8
	case theme.SizeNameDialogRadius, theme.SizeNamePopupRadius, theme.SizeNameMenuRadius:
		return 12
	}
	return theme.DefaultTheme().Size(n)
}

// bare quita los fondos de una lista: sirve para la consola.
type bare struct{ fyne.Theme }

func (b bare) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameHover, theme.ColorNameSelection, theme.ColorNameFocus:
		return color.Transparent
	}
	return b.Theme.Color(n, v)
}

func (b bare) Size(n fyne.ThemeSizeName) float32 {
	if n == theme.SizeNamePadding {
		return 0
	}
	return b.Theme.Size(n)
}

func stateColor(v core.Snapshot) color.NRGBA {
	switch {
	case v.State == core.Running:
		return colGreen
	case v.State == core.Sleeping:
		return colSky
	case v.State != core.Stopped:
		return colGold
	case v.Err != nil:
		return colRed
	}
	return colDim
}
