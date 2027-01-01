package world

import (
	"cmp"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Place es una carpeta, un mundo o un .zip que se puede abrir.
type Place struct{ Path, Label, Kind string }

const (
	KindWorld = "mundo"
	KindZip   = "archivo .zip"
	KindDir   = "carpeta"
	KindJar   = "archivo .jar"
	KindImage = "imagen"
	KindPack  = "modpack"
)

// Places son los sitios donde suele haber mundos: Minecraft, discos y descargas.
// extra va primero si existe.
func Places(extra ...Place) []Place {
	var out []Place
	add := func(path, label string) {
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			out = append(out, Place{path, label, KindDir})
		}
	}
	for _, p := range extra {
		add(p.Path, p.Label)
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		add(filepath.Join(os.Getenv("APPDATA"), ".minecraft", "saves"), idioma.T("Mis mundos de Minecraft"))
		for c := 'D'; c <= 'Z'; c++ {
			add(string(c)+`:\`, idioma.T("Disco o USB ")+string(c)+":")
		}
	case "darwin":
		add(filepath.Join(home, "Library", "Application Support", "minecraft", "saves"), idioma.T("Mis mundos de Minecraft"))
		vols, _ := filepath.Glob("/Volumes/*")
		for _, v := range vols {
			add(v, idioma.T("Disco o USB: ")+filepath.Base(v))
		}
	default:
		add(filepath.Join(home, ".minecraft", "saves"), idioma.T("Mis mundos de Minecraft"))
		user := filepath.Base(home)
		for _, pattern := range []string{"/run/media/" + user + "/*", "/media/" + user + "/*", "/mnt/*"} {
			vols, _ := filepath.Glob(pattern)
			for _, v := range vols {
				add(v, idioma.T("Disco o USB: ")+filepath.Base(v))
			}
		}
	}
	for _, d := range []string{"Downloads", idioma.T("Descargas")} {
		add(filepath.Join(home, d), idioma.T("Descargas"))
	}
	add(home, idioma.T("Carpeta personal"))
	return out
}

// List enseña solo lo que sirve aqui: mundos, archivos .zip y carpetas.
func List(dir string) ([]Place, error) { return listPlaces(dir, KindZip, ".zip") }

// ListFiles enseña los archivos de una clase: KindJar, KindImage o KindPack.
func ListFiles(dir, kind string) ([]Place, error) {
	if kind == KindImage {
		return listPlaces(dir, kind, ".png", ".jpg", ".jpeg", ".gif")
	}
	if kind == KindPack {
		return listPlaces(dir, kind, ".zip", ".mrpack")
	}
	return listPlaces(dir, KindJar, ".jar")
}

func listPlaces(dir, kind string, exts ...string) ([]Place, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Place
	for _, e := range entries {
		name, path := e.Name(), filepath.Join(dir, e.Name())
		if strings.HasPrefix(name, ".") && name != ".minecraft" {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			st, err := os.Stat(path)
			isDir = err == nil && st.IsDir()
		}
		switch {
		case isDir && kind == KindZip && IsWorld(path):
			out = append(out, Place{path, name, KindWorld})
		case isDir:
			out = append(out, Place{path, name, KindDir})
		case slices.Contains(exts, strings.ToLower(filepath.Ext(name))):
			out = append(out, Place{path, name, kind})
		}
	}
	order := map[string]int{KindWorld: 0, KindZip: 1, KindJar: 1, KindImage: 1, KindPack: 1, KindDir: 2}
	slices.SortStableFunc(out, func(a, b Place) int {
		return cmp.Or(order[a.Kind]-order[b.Kind], strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label)))
	})
	return out, nil
}
