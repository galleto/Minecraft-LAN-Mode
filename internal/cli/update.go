package cli

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/update"
)

// release es una version nueva; las pruebas lo sustituyen.
type release interface {
	Notes() string
	Install(context.Context, download.Progress) error
}

type (
	releaseMsg struct {
		tag string
		r   release
	}
	updateStepMsg struct{ done, total int64 }
	updatedMsg    struct{ err error }
)

func (u *ui) showUpdate() tea.Cmd {
	notes := u.release.Notes()
	if notes == "" {
		notes = idioma.T("Mejoras y correcciones. Los detalles están en GitHub.")
	}
	u.push(newDialog(u, idioma.T("Novedades de CraftEnCasa ")+u.newTag, printable(notes),
		item{label: idioma.T("Actualizar"), enter: func() tea.Cmd {
			if u.app.Active() {
				return u.notify(idioma.T("Apaga tus servidores antes de actualizar, para que nadie pierda su partida."), true)
			}
			u.pop()
			ctx, cancel := context.WithCancel(context.Background())
			u.push(&updateScreen{u: u, cancel: cancel})
			r := u.release
			return func() tea.Msg {
				return updatedMsg{r.Install(ctx, func(_ string, done, total int64) { u.send(updateStepMsg{done, total}) })}
			}
		}},
		item{label: idioma.T("Ahora no"), enter: func() tea.Cmd { u.pop(); return nil }}))
	return nil
}

// updateScreen es la descarga. Salir de ella la cancela.
type updateScreen struct {
	u           *ui
	cancel      func()
	done, total int64
}

func (s *updateScreen) title() string { return idioma.T("Actualizando la app") }
func (s *updateScreen) help() []hint  { return []hint{{"Esc", idioma.T("cancelar")}} }
func (s *updateScreen) close()        { s.cancel() }
func (s *updateScreen) loading() bool { return true }

func (s *updateScreen) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case updateStepMsg:
		s.done, s.total = msg.done, msg.total
	case updatedMsg:
		s.u.pop()
		if msg.err != nil {
			s.u.push(newDialog(s.u, idioma.T("No se pudo actualizar"), printable(msg.err.Error())+"\n\n"+idioma.T("Descárgala a mano en:")+"\n"+update.Page,
				item{label: idioma.T("Volver"), enter: func() tea.Cmd { s.u.pop(); return nil }}))
			return nil
		}
		s.u.bye = fmt.Sprintf(idioma.T("Listo: ya tienes CraftEnCasa %s. Ábrela otra vez para usarla."), s.u.newTag)
		return s.u.quit()
	}
	return nil
}

func (s *updateScreen) view(w, _ int) string {
	if s.total > 0 && s.done < s.total {
		return s.u.spin() + " " + idioma.T("Descargando la versión nueva") + "\n\n" + s.u.bar(s.done, s.total, min(w, 50))
	}
	return s.u.spin() + " " + idioma.T("Comprobando que abre bien")
}
