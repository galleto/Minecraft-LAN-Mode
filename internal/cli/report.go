package cli

import (
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// report guarda el texto en un archivo: el usuario lo revisa y lo manda si quiere.
func (u *ui) report(s *core.Server) tea.Cmd {
	p := newPrompt(u, idioma.T("Reportar un problema"), idioma.T("¿Qué hacías y qué pasó?"), "", func(what string) (tea.Cmd, error) {
		text := u.app.Report(s, what)
		path := filepath.Join(u.app.DataDir(), "reporte.txt")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			return nil, err
		}
		u.pop()
		u.push(newDialog(u, idioma.T("Reporte listo"), idioma.T(core.ReportHelp)+idioma.T("\n\nEstá en:\n")+printable(path)+idioma.T("\n\nMándalo en https://github.com/galleto/CraftEnCasa/issues"),
			item{label: idioma.T("Copiar el reporte"), enter: func() tea.Cmd {
				return tea.Batch(tea.SetClipboard(text), u.notify(idioma.T("Reporte enviado al portapapeles"), false))
			}},
			item{label: idioma.T("Volver"), enter: func() tea.Cmd { u.pop(); return nil }}))
		return nil, nil
	})
	p.input.CharLimit = 500
	u.push(p)
	return nil
}
