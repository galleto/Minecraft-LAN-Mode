package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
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
	key := fmt.Sprint(v.Remote, v.State == core.Running, v.State == core.Sleeping, v.FarBusy, v.FarAddress, v.FarPort, v.Bedrock, v.FarStay, v.FarSoon, core.FarUntilText(v))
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
	title := newLine(idioma.T(core.FarTitle), 20, colText, true)
	list := button(idioma.T("Ir a Jugadores"), nil, func() { c.p.open(playersIndex) })
	switch {
	case v.State != core.Running && (v.State != core.Sleeping || v.FarAddress == ""):
		c.root.Add(card(vbox(6, title, flush(para(idioma.T(core.FarSteps))))))
	case v.FarBusy:
		c.root.Add(card(vbox(10, title, newLine(idioma.T(core.FarBusy), 14, colText, false), slim(widget.NewProgressBarInfinite()), container.NewHBox(button(idioma.T("Cancelar"), nil, func() { go s.CloseFar() })))))
	case v.FarAddress == "":
		open := primary(idioma.T(core.FarOpen), nil, func() {
			u.ask(idioma.T(core.FarOpen), core.FarAskText(s.Snapshot()), idioma.T(core.FarOpen), false, func() {
				u.async(func() {
					if err := s.OpenFar(nil); err != nil {
						fyne.Do(func() { u.fail(err) })
					}
				})
			})
		})
		c.root.Add(card(vbox(8, title, flush(para(idioma.T(core.FarHelp))), hint(idioma.T(core.FarList)), container.NewHBox(open, list))))
	default:
		address, port := v.FarAddress, v.FarPort
		copied := func(text, done string) func() {
			return func() { u.fy.Clipboard().SetContent(text); u.toast(done, false) }
		}
		shut := button(idioma.T(core.FarClose), nil, func() { go s.CloseFar() })
		phones := vbox(0)
		if !v.Pure() && v.Bedrock != 0 {
			phones = vbox(8, flush(para(idioma.T(core.FarPhones))), container.NewHBox(button(idioma.T("Copiar invitación de Bedrock"), theme.ContentCopyIcon(),
				copied(core.FarBedrockInvite(v), idioma.T("Invitación de Bedrock copiada. Pégasela a tu amigo.")))))
		}
		visible(phones, len(phones.Objects) > 0)
		stay := button(idioma.T(core.FarStay), nil, func() { c.stay(true) })
		if v.FarStay {
			stay = button(idioma.T(core.FarLimit), nil, func() { c.stay(false) })
		}
		clock := vbox(8, newLine(core.FarUntilText(v), 13, colText, false), container.NewHBox(stay))
		if v.FarSoon {
			clock = notice(core.FarSoonText(v), colGold, container.NewHBox(primary(idioma.T(core.FarMore), nil, s.FarExtend), stay))
		}
		whole, about, text := address, fmt.Sprintf(idioma.T("Puerto: %d"), port), core.FarInvite(v)
		if !v.Pure() {
			whole, about = fmt.Sprintf("%s:%d", address, port), idioma.T("En Minecraft: Multijugador > Añadir servidor")
		}
		where := newLine(whole, 20, colGreen, true)
		where.text.TextStyle.Monospace = true
		c.root.Add(card(vbox(8, title, newLine(idioma.T("La entrada está abierta. Mándales la invitación, o esta dirección:"), 14, colText, false), where,
			newLine(about, 13, colText, false),
			container.NewHBox(primary(idioma.T("Copiar invitación"), theme.ContentCopyIcon(), copied(text, idioma.T("Invitación copiada. Pégasela a tu amigo."))),
				button(idioma.T("Solo la dirección"), nil, copied(whole, idioma.T("Dirección copiada"))), list, shut), phones, clock,
			hint(idioma.T(core.FarList)), hint(idioma.T(core.FarSecret)))))
	}
	c.root.Refresh()
	return true
}

func (c *farCard) stay(on bool) {
	if err := c.p.srv.SetFarStay(on); err != nil {
		c.p.u.fail(err)
	}
}
