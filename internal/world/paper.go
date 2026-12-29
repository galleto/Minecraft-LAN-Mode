package world

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Desde la 26.1, Paper guarda estos datos en cada dimension y los quita de su sitio
// normal. Sin world_gen_settings, los demas servidores no abren el mundo.
var paperData = []string{"world_gen_settings.dat", "game_rules.dat", "weather.dat", "world_clocks.dat", "scheduled_events.dat"}

const commonData = "data/minecraft"

func dimData(dim string) string { return path.Join("dimensions/minecraft", dim, commonData) }

// FromPaper deja los datos del mundo name donde los buscan Vanilla, Fabric y el juego.
// Si no viene de Paper 26 no cambia nada.
func FromPaper(root *os.Root, name string) error {
	at := func(dir, file string) string {
		return filepath.Join(name, filepath.FromSlash(dir), file)
	}
	if _, err := root.Lstat(at(dimData("overworld"), paperData[0])); err != nil {
		return nil
	}
	if err := root.MkdirAll(at(commonData, ""), 0o755); err != nil {
		return err
	}
	for _, f := range paperData {
		// Los del Overworld son los ultimos que uso Paper.
		if err := root.Rename(at(dimData("overworld"), f), at(commonData, f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		// Si vuelve a Paper, los de las otras dimensiones se crean otra vez a partir de estos.
		for _, dim := range []string{"the_nether", "the_end"} {
			if err := root.Remove(at(dimData(dim), f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
