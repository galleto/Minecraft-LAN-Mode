package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
)

// farCard abre y cierra la entrada para los de fuera, y da la direccion.
type farCard struct {
	p     *serverPage
	root  *fyne.Container
	shown string
}

func newFarCard(p *serverPage) *farCard {
	c := &farCard{p: p, root: container.NewStack()}
	c.root.Hide()
	return c
}

// refresh dice si cambio algo.
func (c *farCard) refresh(v core.Snapshot) bool {
	key := fmt.Sprint(v.Remote, v.State == core.Running, v.FarBusy, v.FarAddress, v.FarPort, v.FarPersonal, v.Bedrock)
	if key == c.shown {
		return false
	}
	c.shown = key
	c.root.Objects = nil
	visible(c.root, v.Remote)
	if !v.Remote {
		return true
	}
	u, s := c.p.u, c.p.srv
	title := newLine(core.FarTitle, 20, colText, true)
	list := button("Ir a Jugadores", nil, func() { c.p.open(playersIndex) })
	switch {
	case v.State != core.Running:
		c.root.Add(card(vbox(6, title, flush(para(core.FarSteps)))))
	case v.FarBusy:
		c.root.Add(card(vbox(10, title, newLine(core.FarBusy, 14, colText, false), slim(widget.NewProgressBarInfinite()), container.NewHBox(button("Cancelar", nil, func() { go s.CloseFar() })))))
	case v.FarAddress == "":
		open := primary(core.FarOpen, nil, func() {
			u.ask(core.FarOpen, core.FarAskText(), core.FarOpen, false, func() {
				u.async(func() {
					if err := s.OpenFar(nil); err != nil {
						fyne.Do(func() { u.fail(err) })
					}
				})
			})
		})
		c.root.Add(card(vbox(8, title, flush(para(core.FarHelp)), hint(core.FarList), container.NewHBox(open, list))))
	default:
		address, port := v.FarAddress, v.FarPort
		copied := func(text, done string) func() {
			return func() { u.fy.Clipboard().SetContent(text); u.toast(done, false) }
		}
		shut := button(core.FarClose, nil, func() { go s.CloseFar() })
		phones := vbox(0)
		if !v.Pure() && v.Bedrock != 0 {
			phones = vbox(8, flush(para(core.FarPhones)), container.NewHBox(button("Copiar invitación de Bedrock", theme.ContentCopyIcon(),
				copied(core.FarBedrockInvite(v), "Invitación de Bedrock copiada. Pégasela a tu amigo."))))
		}
		visible(phones, len(phones.Objects) > 0)
		if v.FarPersonal {
			c.root.Add(card(vbox(8, title, newLine("La entrada está abierta.", 14, colGreen, true), flush(para(core.FarEach)),
				container.NewHBox(primary("Ir a Jugadores", nil, func() { c.p.open(playersIndex) }), shut), phones, hint(core.FarList), hint(core.FarSecret))))
			break
		}
		whole, about, text := address, fmt.Sprintf("Puerto: %d", port), core.FarInvite(v)
		if !v.Pure() {
			whole, about = fmt.Sprintf("%s:%d", address, port), "En Minecraft: Multijugador > Añadir servidor"
		}
		where := newLine(whole, 20, colGreen, true)
		where.text.TextStyle.Monospace = true
		c.root.Add(card(vbox(8, title, newLine("La entrada está abierta. Mándales la invitación, o esta dirección:", 14, colText, false), where,
			newLine(about, 13, colText, false),
			container.NewHBox(primary("Copiar invitación", theme.ContentCopyIcon(), copied(text, "Invitación copiada. Pégasela a tu amigo.")),
				button("Solo la dirección", nil, copied(whole, "Dirección copiada")), list, shut), phones,
			hint(core.FarList), hint(core.FarSecret))))
	}
	c.root.Refresh()
	return true
}
