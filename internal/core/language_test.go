package core

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

func TestLanguageIsRemembered(t *testing.T) {
	defer idioma.SetEnglish(false)
	dir := t.TempDir()
	open := func() *App {
		t.Helper()
		a, _, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open()
	if idioma.English() || Stopped.String() != "Apagado" {
		t.Fatal("de fabrica tiene que ser español")
	}
	if err := a.SwitchLanguage(); err != nil || Stopped.String() != "Off" {
		t.Fatal(err, Stopped)
	}
	var b Backup
	b.Time, b.Provider = time.Date(2026, 12, 31, 16, 5, 0, 0, time.Local), "paper"
	when, what := b.Label()
	if when != "31 Dec 2026, 16:05" || what != "manual backup" {
		t.Error(when, what)
	}
	if p := remotePage(); !strings.Contains(p, `lang="en"`) || !strings.Contains(p, "It works!") {
		t.Error("la página de prueba no cambió de idioma")
	}
	idioma.SetEnglish(false)
	a = open()
	if !idioma.English() {
		t.Error("no recordó el inglés")
	}
	if a.SwitchLanguage(); idioma.English() {
		t.Error("no volvió al español")
	}
	os.WriteFile(a.preferencesFile(), []byte("roto"), 0o644)
	if open(); idioma.English() {
		t.Error("con el archivo dañado tiene que quedar en español")
	}
}
