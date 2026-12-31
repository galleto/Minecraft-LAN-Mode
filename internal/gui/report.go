package gui

import (
	"net/url"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// report enseña lo que se va a mandar; quien lo manda es el usuario.
func (u *ui) report(s *core.Server) {
	what, text := widget.NewMultiLineEntry(), widget.NewMultiLineEntry()
	what.SetPlaceHolder(idioma.T("¿Qué hacías y qué pasó?"))
	what.SetMinRowsVisible(2)
	text.TextStyle.Monospace = true
	fill := func(string) { text.SetText(u.app.Report(s, what.Text)) }
	what.OnChanged = fill
	fill("")
	var m *modal
	m = u.modal(idioma.T("Reportar un problema"), 720, fixedHeight(400, container.NewBorder(
		vbox(10, hint(idioma.T("La app no envía nada sola: tú revisas el texto y lo mandas.")), what), nil, nil, nil, pad(text, 10, 0))),
		button(idioma.T("Cerrar"), nil, func() { m.close() }),
		button(idioma.T("Copiar"), theme.ContentCopyIcon(), func() {
			u.fy.Clipboard().SetContent(text.Text)
			u.toast(idioma.T("Reporte copiado. Puedes pegarlo en un mensaje para Galleto."), false)
		}),
		primary(idioma.T("Abrir en GitHub"), theme.MailSendIcon(), func() {
			to, err := url.Parse(core.IssueURL(text.Text))
			if err == nil {
				err = u.fy.OpenURL(to)
			}
			if err != nil {
				u.fail(err)
				return
			}
			m.close()
			u.toast(idioma.T("Se abrió GitHub con el reporte escrito. Revísalo y pulsa el botón para crearlo."), false)
		}))
}
