package world

import (
	"os"
	"path/filepath"
	"testing"
)

func TestList(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"zeta", "aldea", ".oculta"} {
		os.Mkdir(filepath.Join(dir, d), 0o755)
	}
	os.WriteFile(filepath.Join(dir, "zeta", "level.dat"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "copia.ZIP"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "foto.png"), nil, 0o644)
	got, err := List(dir)
	if err != nil || len(got) != 3 || got[0].Label != "zeta" || got[0].Kind != KindWorld || got[1].Kind != KindZip || got[2].Label != "aldea" {
		t.Errorf("%+v %v", got, err)
	}
}
