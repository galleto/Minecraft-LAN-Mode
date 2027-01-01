package gui

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/update"
)

// release es lo que la ventana necesita de una version nueva; las pruebas lo sustituyen.
type release interface {
	Notes() string
	Install(context.Context, download.Progress) error
}

// seekUpdates mira al abrir y cada tanto. Sin internet no dice nada.
func (u *ui) seekUpdates(done <-chan struct{}) {
	update.Clean()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		r, err := update.Check(ctx)
		cancel()
		if err == nil && r != nil {
			fyne.Do(func() { u.offer(r.Tag, r) })
		}
		select {
		case <-done:
			return
		case <-time.After(update.Every):
		}
	}
}

// offer deja el aviso en la barra lateral hasta que se actualice.
func (u *ui) offer(tag string, r release) {
	if u.quitting || u.newTag == tag {
		return
	}
	u.newTag, u.release = tag, r
	u.updateRow.Objects = []fyne.CanvasObject{u.newUpdateRow()}
	u.updateRow.Show()
	u.win.Content().Refresh()
	u.toast(fmt.Sprintf(idioma.T("Ya salió CraftEnCasa %s. Mira qué trae en la barra de la izquierda."), tag), false)
}

func (u *ui) newUpdateRow() fyne.CanvasObject {
	text := vbox(1, newLine(idioma.T("Actualizar la app"), 14, colGold, true), newLine(u.newTag, 12, colCreamD, false))
	icon := container.NewCenter(widget.NewIcon(theme.NewColoredResource(theme.DownloadIcon(), theme.ColorNameWarning)))
	row := newPress(pad(container.NewBorder(nil, nil, icon, nil, pad(text, 0, 8)), 9, 12), u.showUpdate)
	row.fill, row.stroke, row.radius, row.hover = colCard, alpha(colGold, 150), 10, colRaised
	return row
}

func (u *ui) showUpdate() {
	notes := u.release.Notes()
	if notes == "" {
		notes = idioma.T("Mejoras y correcciones. Los detalles están en GitHub.")
	}
	scroll := container.NewVScroll(para(notes))
	var m *modal
	m = u.modal(idioma.T("Novedades de CraftEnCasa ")+u.newTag, 560,
		vbox(12, fixedHeight(170, scroll), hint(idioma.T("Tus servidores y mundos no se tocan. La app se cierra y se abre sola al terminar."))),
		button(idioma.T("Ver en GitHub"), nil, u.openReleases),
		button(idioma.T("Ahora no"), nil, func() { m.close() }),
		primary(idioma.T("Actualizar"), theme.DownloadIcon(), func() {
			switch {
			case u.app.Active():
				u.toast(idioma.T("Apaga tus servidores antes de actualizar, para que nadie pierda su partida."), true)
				m.close()
			case u.unsaved():
				m.close()
				u.ask(idioma.T("Tienes cambios sin guardar"), idioma.T("Hay ajustes que no has guardado."), idioma.T("Descartar"), true, u.install)
			default:
				m.close()
				u.install()
			}
		}))
}

func (u *ui) openReleases() {
	to, err := url.Parse(update.Page)
	if err == nil {
		err = u.fy.OpenURL(to)
	}
	if err != nil {
		u.fail(err)
	}
}

// install tapa la ventana mientras tanto: nadie puede encender un servidor a la mitad.
func (u *ui) install() {
	ctx, cancel := context.WithCancel(context.Background())
	bar, text := newBar(), newLine(idioma.T("Descargando la versión nueva"), 14, colText, false)
	stop := button(idioma.T("Cancelar"), nil, cancel)
	m := u.modal(idioma.T("Actualizando la app"), 460, vbox(12, text, slim(bar)), stop)
	m.canClose = false
	r := u.release
	u.async(func() {
		err := r.Install(ctx, func(_ string, done, total int64) {
			fyne.Do(func() {
				if total > 0 {
					bar.SetValue(float64(done) / float64(total))
				}
				if done == total {
					text.set(idioma.T("Comprobando que abre bien"), colText)
				}
			})
		})
		cancel()
		fyne.Do(func() {
			m.close()
			switch {
			case err == nil:
				u.restart = true
				u.shutdown()
			case errors.Is(err, context.Canceled):
				u.toast(idioma.T("Actualización cancelada. Sigues con la misma versión."), false)
			default:
				u.updateFailed(err)
			}
		})
	})
}

func (u *ui) updateFailed(err error) {
	u.ask(idioma.T("No se pudo actualizar"), capital(err.Error())+".", idioma.T("Descargar a mano"), false, u.openReleases)
}
