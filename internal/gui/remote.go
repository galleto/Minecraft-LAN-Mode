package gui

import (
	"context"
	"fmt"
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// remoteTest es lo que la ventana usa de una prueba.
type remoteTest interface {
	Status() cookieremote.Status
	Close()
}

var ( // las pruebas los sustituyen
	remoteLook  = core.RemoteLook
	startRemote = func(ctx context.Context, changed func()) (remoteTest, error) {
		t, err := core.StartRemoteTest(ctx, nil, changed)
		if err != nil {
			return nil, err
		}
		return t, nil
	}
)

// tryCard ofrece la prueba debajo de las dos tarjetas.
func (u *ui) tryCard() fyne.CanvasObject {
	return card(container.NewBorder(nil, nil, nil, centerV(button(idioma.T(core.RemoteTry), theme.SearchIcon(), u.tryRemote)),
		vbox(2, newLine(idioma.T(core.RemoteTryAsk), 16, colText, true), newLine(idioma.T(core.RemoteTryHelp), 13, colDim, false))))
}

const tryWidth = 600

// tryRemote mira la conexion y, si hay esperanza, ofrece la prueba de verdad.
func (u *ui) tryRemote() {
	ctx, cancel := context.WithCancel(context.Background())
	m := u.modal(idioma.T(core.RemoteTry), tryWidth, vbox(12, para(idioma.T(core.RemoteLooking)), slim(widget.NewProgressBarInfinite())),
		button(idioma.T("Cancelar"), nil, func() { u.closeTop() }))
	m.onClose = cancel
	u.async(func() {
		a := remoteLook(ctx)
		fyne.Do(func() {
			if ctx.Err() != nil {
				return
			}
			m.close()
			body := vbox(12, answer(a))
			if a.Verdict == core.RemoteNo {
				u.modal(idioma.T(core.RemoteTry), tryWidth, body, button(idioma.T("Probar otra vez"), nil, func() { u.closeTop(); u.tryRemote() }), primary(idioma.T("Entendido"), nil, u.closeTop))
				return
			}
			body.Add(para(core.RemoteStartText()))
			u.modal(idioma.T(core.RemoteTry), tryWidth, body, button(idioma.T("Ahora no"), nil, u.closeTop), primary(idioma.T(core.RemoteStart), theme.MediaPlayIcon(), func() { u.closeTop(); u.runRemote() }))
		})
	})
}

func (u *ui) closeTop() {
	if n := len(u.modals); n > 0 {
		u.modals[n-1].close()
	}
}

func answer(a core.RemoteAnswer) fyne.CanvasObject {
	c := map[core.Verdict]color.NRGBA{core.RemoteYes: colGreen, core.RemoteNo: colRed, core.RemoteMaybe: colGold}[a.Verdict]
	stripe := box(c, 2)
	stripe.SetMinSize(fyne.NewSize(4, 4))
	return container.NewBorder(nil, nil, stripe, nil, pad(vbox(0, newLine(a.Title, 18, colText, true), pad(para(a.Text), -4, -8)), 2, 12))
}

// runRemote abre la prueba y enseña los enlaces hasta que termina.
func (u *ui) runRemote() {
	ctx, cancel := context.WithCancel(context.Background())
	m := u.modal(idioma.T(core.RemoteTry), tryWidth, vbox(12, para(idioma.T("Preparando la prueba…")), slim(widget.NewProgressBarInfinite())),
		button(idioma.T("Cancelar"), nil, func() { u.closeTop() }))
	m.onClose = cancel
	update := make(chan struct{}, 1)
	changed := func() {
		select {
		case update <- struct{}{}:
		default:
		}
	}
	u.async(func() {
		t, err := startRemote(ctx, changed)
		fyne.Do(func() {
			if ctx.Err() != nil {
				if t != nil {
					go t.Close()
				}
				return
			}
			m.close()
			if err != nil {
				u.fail(err)
				return
			}
			u.showRemote(t, update)
		})
	})
}

func (u *ui) showRemote(t remoteTest, update <-chan struct{}) {
	s := t.Status()
	result, left := container.NewStack(answer(core.RemoteResult(s))), newLine("", 13, colDim, false)
	links := vbox(8)
	for i, l := range s.Links {
		name := idioma.T("Copiar el enlace")
		if len(s.Links) > 1 {
			name = fmt.Sprintf(idioma.T("Copiar el enlace %d"), i+1)
		}
		links.Add(container.NewBorder(nil, nil, nil, button(name, theme.ContentCopyIcon(), func() {
			u.fy.Clipboard().SetContent(l.URL)
			u.toast(idioma.T("Enlace copiado"), false)
		}), centerV(newLine(l.URL, 13, colText, false))))
	}
	how := idioma.T(core.RemoteHow)
	if len(s.Links) > 1 {
		how += idioma.T(" Con que abra uno de los dos, basta.")
	}
	steps := vbox(8, para(how), links)
	if len(s.Links) == 1 && s.Links[0].V6 {
		steps.Add(hint(idioma.T(core.RemoteNeedsV6)))
	}
	steps.Add(hint(idioma.T(core.RemotePrivate)))
	var finish *widget.Button
	m := u.modal(idioma.T(core.RemoteTry), tryWidth, vbox(14, result, steps, left), func() fyne.CanvasObject {
		finish = button(idioma.T("Terminar la prueba"), nil, u.closeTop)
		return finish
	}())
	m.canClose = false // Esc no debe cortar la prueba sin querer
	u.remote = t
	done := make(chan struct{})
	m.onClose = func() {
		close(done)
		u.remote = nil
		go t.Close()
	}
	shown := core.RemoteResult(s)
	draw := func() {
		s := t.Status()
		if a := core.RemoteResult(s); a != shown {
			shown = a
			result.Objects = []fyne.CanvasObject{answer(a)}
			result.Refresh()
		}
		if s.Ended {
			steps.Hide()
			left.set(idioma.T("La prueba terminó y la entrada quedó cerrada."), colDim)
			finish.SetText(idioma.T("Cerrar"))
			return
		}
		d := max(0, time.Until(s.Until)).Round(time.Second)
		left.set(fmt.Sprintf(idioma.T("Se cierra sola en %d:%02d"), int(d.Minutes()), int(d.Seconds())%60), colDim)
	}
	draw()
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-update:
			case <-tick.C:
			}
			fyne.Do(func() {
				select {
				case <-done:
				default:
					draw()
				}
			})
		}
	}()
}
