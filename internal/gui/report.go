package gui

import (
	"net/url"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
)

// report enseña lo que se va a mandar; quien lo manda es el usuario.
func (u *ui) report(s *core.Server) {
	what, text := widget.NewMultiLineEntry(), widget.NewMultiLineEntry()
	what.SetPlaceHolder("¿Qué hacías y qué pasó?")
	what.SetMinRowsVisible(2)
	text.TextStyle.Monospace = true
	fill := func(string) { text.SetText(u.app.Report(s, what.Text)) }
	what.OnChanged = fill
	fill("")
	var m *modal
	m = u.modal("Reportar un problema", 720, fixedHeight(400, container.NewBorder(
		vbox(10, hint("La app no envía nada sola: tú revisas el texto y lo mandas."), what), nil, nil, nil, pad(text, 10, 0))),
		button("Cerrar", nil, func() { m.close() }),
		button("Copiar", theme.ContentCopyIcon(), func() {
			u.fy.Clipboard().SetContent(text.Text)
			u.toast("Reporte copiado. Puedes pegarlo en un mensaje para Galleto.", false)
		}),
		primary("Abrir en GitHub", theme.MailSendIcon(), func() {
			to, err := url.Parse(core.IssueURL(text.Text))
			if err == nil {
				err = u.fy.OpenURL(to)
			}
			if err != nil {
				u.fail(err)
				return
			}
			m.close()
			u.toast("Se abrió GitHub con el reporte escrito. Revísalo y pulsa el botón para crearlo.", false)
		}))
}
