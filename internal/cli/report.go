package cli

import (
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
)

// report guarda el texto en un archivo: el usuario lo revisa y lo manda si quiere.
func (u *ui) report(s *core.Server) tea.Cmd {
	p := newPrompt(u, "Reportar un problema", "¿Qué hacías y qué pasó?", "", func(what string) (tea.Cmd, error) {
		text := u.app.Report(s, what)
		path := filepath.Join(u.app.DataDir(), "reporte.txt")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			return nil, err
		}
		u.pop()
		u.push(newDialog(u, "Reporte listo", core.ReportHelp+"\n\nEstá en:\n"+printable(path)+"\n\nMándalo en https://github.com/galleto/CraftEnCasa/issues",
			item{label: "Copiar el reporte", enter: func() tea.Cmd {
				return tea.Batch(tea.SetClipboard(text), u.notify("Reporte enviado al portapapeles", false))
			}},
			item{label: "Volver", enter: func() tea.Cmd { u.pop(); return nil }}))
		return nil, nil
	})
	p.input.CharLimit = 500
	u.push(p)
	return nil
}
