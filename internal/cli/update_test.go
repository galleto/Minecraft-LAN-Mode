package cli

import (
	"context"
	"errors"
	"testing"

	"github.com/galleto/CraftEnCasa/internal/download"
)

type fakeRelease struct{ err error }

func (f *fakeRelease) Notes() string { return "• Cookie-saver" }
func (f *fakeRelease) Install(_ context.Context, p download.Progress) error {
	p("x", 1, 2)
	return f.err
}

func TestUpdate(t *testing.T) {
	u := newTest(t)
	f := &fakeRelease{err: errors.New("se cortó")}
	u.Update(releaseMsg{"v9.0.0", f})
	u.see(t, "Ya salió CraftEnCasa v9.0.0", "Actualizar la app")
	u.showUpdate()
	u.see(t, "Novedades de CraftEnCasa v9.0.0", "• Cookie-saver", "Ahora no")
	u.press("enter")
	u.Update(updateStepMsg{1, 2})
	u.see(t, "Descargando la versión nueva")
	u.Update(updatedMsg{f.err})
	u.see(t, "No se pudo actualizar", "se cortó", "releases/latest")
	u.press("enter")

	u.showUpdate()
	u.press("enter")
	if u.Update(updatedMsg{}); u.bye == "" {
		t.Error("no avisó que terminó")
	}
}
