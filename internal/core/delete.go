package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/world"
)

const trashPrefix = ".eliminado-"

// Delete borra un servidor apagado y su mundo. Con keepCopy guarda antes una copia
// del mundo y devuelve su ruta; si la copia falla, no se borra nada.
func (a *App) Delete(s *Server, keepCopy bool) (backupPath string, err error) {
	ctx, err := s.begin(idioma.T("Eliminando"))
	if err != nil {
		return "", errors.New(idioma.T("detén el servidor antes de eliminarlo"))
	}
	deleted := false
	defer func() {
		if !deleted {
			s.finish("", nil)
		}
	}()

	// Solo se borra una carpeta de verdad que este justo dentro de servers/.
	if s.id == "" || s.id != filepath.Base(s.id) || !filepath.IsLocal(s.id) || filepath.Join(a.serversDir(), s.id) != s.dir {
		return "", errors.New(idioma.T("la carpeta de ese servidor no está dentro de la app; no se borra nada"))
	}
	root, err := os.OpenRoot(a.serversDir())
	if err != nil {
		return "", err
	}
	defer root.Close()
	st, err := root.Lstat(s.id)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New(idioma.T("la carpeta de ese servidor es un enlace a otro sitio; no se borra nada"))
	}

	dir, err := s.worldDir()
	if err != nil {
		return "", err
	}
	if world.InUse(dir) {
		return "", errors.New(idioma.T("otro programa tiene abierto el mundo de este servidor; ciérralo antes"))
	}
	if _, serr := os.Stat(dir); keepCopy && serr == nil {
		s.say(idioma.T("Copiando el mundo"))
		if backupPath, err = s.backupWorld(ctx, idioma.T("antes de eliminar el servidor")); err != nil {
			return "", fmt.Errorf(idioma.T("no se eliminó nada porque falló la copia del mundo: %w"), err)
		}
	}
	if err := ctx.Err(); err != nil {
		return backupPath, errors.New(idioma.T("cancelado: no se eliminó nada"))
	}

	// Primero se aparta: si algo lo impide (en Windows, un archivo abierto) no se
	// pierde nada.
	s.say(idioma.T("Eliminando"))
	trash := trashPrefix + s.id
	if err := removeTree(root, trash); err != nil {
		return backupPath, err
	}
	if err := root.Rename(s.id, trash); err != nil {
		return backupPath, fmt.Errorf(idioma.T("no se eliminó nada: %w"), err)
	}
	deleted = true
	a.mu.Lock()
	a.servers = slices.DeleteFunc(a.servers, func(x *Server) bool { return x == s })
	a.mu.Unlock()
	err = removeTree(root, trash)
	s.finish("", nil)
	if err != nil {
		return backupPath, fmt.Errorf(idioma.T("el servidor se eliminó, pero quedaron archivos en %s: %w"), filepath.Join(a.serversDir(), trash), err)
	}
	return backupPath, nil
}

// Has indica si el servidor sigue existiendo.
func (a *App) Has(s *Server) bool { return slices.Contains(a.Servers(), s) }

// removeTree borra name y su contenido. Mira cada elemento y quita los enlaces sin
// entrar en ellos: no se usa Root.RemoveAll porque bajo Wine los sigue y borraria
// lo que hay al otro lado.
func removeTree(root *os.Root, name string) error {
	st, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.IsDir() && st.Mode()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
		d, err := root.Open(name)
		if err != nil {
			return err
		}
		entries, err := d.ReadDir(-1)
		d.Close()
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := removeTree(root, filepath.Join(name, e.Name())); err != nil {
				return err
			}
		}
	}
	return root.Remove(name)
}
