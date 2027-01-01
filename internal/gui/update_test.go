package gui

import (
	"context"
	"errors"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/galleto/CraftEnCasa/internal/download"
)

type fakeRelease struct {
	err       error
	installed int
}

func (f *fakeRelease) Notes() string { return "• Cookie-saver" }
func (f *fakeRelease) Install(_ context.Context, p download.Progress) error {
	f.installed++
	p("x", 1, 2)
	p("x", 2, 2)
	return f.err
}

func TestUpdate(t *testing.T) {
	u := newTest(t, 1)
	f := &fakeRelease{err: errors.New("se cortó")}
	u.offer("v9.0.0", f)
	see(t, u, "Actualizar la app", "v9.0.0", "Ya salió CraftEnCasa v9.0.0")
	shotIf(t, u, "actualizar-aviso")

	test.Tap(u.updateRow.Objects[0].(*press))
	see(t, u, "Novedades de CraftEnCasa v9.0.0", "• Cookie-saver", "Tus servidores y mundos no se tocan")
	shotIf(t, u, "actualizar-novedades")
	tapButton(t, u, "Ahora no")
	if f.installed != 0 || len(u.modals) != 0 {
		t.Fatal("se actualizó sin permiso")
	}

	u.showUpdate()
	tapButton(t, u, "Actualizar")
	see(t, u, "No se pudo actualizar", "Se cortó.", "Descargar a mano")
	if f.installed != 1 || u.restart || u.quitting {
		t.Fatal("se cerró aunque falló")
	}
	tapButton(t, u, "Cancelar")

	f.err = nil
	u.showUpdate()
	tapButton(t, u, "Actualizar")
	if !u.restart || !u.quitting {
		t.Fatal("no se reinició")
	}
}
