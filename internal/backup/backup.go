// Package backup guarda y recupera copias del mundo en .zip.
package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Meta va en el comentario del .zip: dice de que servidor y por que se hizo.
type Meta struct {
	Reason     string `json:"reason"`
	Provider   string `json:"provider"`
	Version    string `json:"version"`
	NonPremium bool   `json:"nonPremium"`
}

// Progress recibe los bytes tratados y el total.
type Progress func(done, total int64)

// Create comprime las carpetas dirs en dst; cada una queda en la raiz con su nombre.
// Nadie debe estar escribiendo en ellas. Si falla o se cancela no queda nada.
func Create(ctx context.Context, dirs []string, dst string, m Meta, p Progress) error {
	total := int64(0)
	for _, dir := range dirs {
		if err := walk(dir, func(_ string, i fs.FileInfo) error { total += i.Size(); return nil }); err != nil {
			return err
		}
	}
	return create(ctx, dst, m, total, p, func(z *zip.Writer, c *counter) error {
		for _, dir := range dirs {
			base := filepath.Dir(dir)
			err := walk(dir, func(p string, i fs.FileInfo) error {
				rel, err := filepath.Rel(base, p)
				if err != nil {
					return err
				}
				return add(z, c, filepath.ToSlash(rel), p, i.ModTime(), -1)
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// File es un archivo del que solo se copian los primeros Size bytes.
type File struct {
	Path, Name string // en el disco y dentro de la copia, con "/"
	Size       int64
}

// CreateFiles es como Create, para un mundo que se sigue usando.
func CreateFiles(ctx context.Context, files []File, dst string, m Meta, p Progress) error {
	total := int64(0)
	for _, f := range files {
		total += f.Size
	}
	return create(ctx, dst, m, total, p, func(z *zip.Writer, c *counter) error {
		for _, f := range files {
			if err := add(z, c, f.Name, f.Path, time.Now(), f.Size); err != nil {
				return err
			}
		}
		return nil
	})
}

func create(ctx context.Context, dst string, m Meta, total int64, p Progress, fill func(*zip.Writer, *counter) error) (err error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	c := &counter{ctx: ctx, report: p, total: total}
	comment, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp, dst)
		}
		if err != nil {
			os.Remove(tmp)
		}
	}()
	z := zip.NewWriter(f)
	if err := z.SetComment(string(comment)); err != nil {
		return err
	}
	if err := fill(z, c); err != nil {
		return err
	}
	return z.Close()
}

// walk recorre los archivos normales. Los enlaces no se siguen.
func walk(dir string, fn func(string, fs.FileInfo) error) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || d.Name() == "session.lock" {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil // temporal que el servidor acaba de quitar
		}
		if err != nil {
			return err
		}
		return fn(p, info)
	})
}

// add copia el archivo entero o, si limit no es negativo, exactamente ese principio.
func add(z *zip.Writer, c *counter, name, path string, modified time.Time, limit int64) error {
	in, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		// Al salir un jugador, Minecraft sustituye su archivo: falta un instante.
		time.Sleep(100 * time.Millisecond)
		if in, err = os.Open(path); errors.Is(err, fs.ErrNotExist) && limit < 0 {
			return nil
		}
	}
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	if err != nil {
		return err
	}
	if limit >= 0 {
		_, err = io.CopyN(w, io.TeeReader(in, c), limit)
		return err
	}
	_, err = io.Copy(w, io.TeeReader(in, c))
	return err
}

type counter struct {
	ctx         context.Context
	done, total int64
	last        time.Time
	report      Progress
}

func (c *counter) Write(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	c.done += int64(len(b))
	if c.report != nil && time.Since(c.last) > 150*time.Millisecond {
		c.last = time.Now()
		c.report(min(c.done, c.total), c.total)
	}
	return len(b), nil
}

// ReadMeta lee los datos de una copia. Las que hizo la app antes de guardarlos, o
// las de otro programa, los devuelven vacios.
func ReadMeta(file string) (m Meta, err error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return m, errors.New(idioma.T("la copia está dañada"))
	}
	defer z.Close()
	if json.Unmarshal([]byte(z.Comment), &m) != nil {
		m = Meta{}
	}
	return m, nil
}

// Extract descomprime una copia en dir, que no debe existir, y devuelve el nombre de
// la carpeta del mundo principal. No crea nada fuera de dir.
func Extract(ctx context.Context, file, dir string, p Progress) (main string, err error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return "", errors.New(idioma.T("la copia está dañada"))
	}
	defer z.Close()
	c := &counter{ctx: ctx, report: p}
	var worlds []string
	for _, f := range z.File {
		c.total += int64(f.UncompressedSize64)
		if d, name := path.Split(f.Name); name == "level.dat" && strings.Count(d, "/") == 1 {
			worlds = append(worlds, strings.TrimSuffix(d, "/"))
		}
	}
	if main = mainWorld(worlds); main == "" {
		return "", errors.New(idioma.T("en esa copia no hay ningún mundo"))
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	for _, f := range z.File {
		if !f.Mode().IsRegular() {
			continue
		}
		if err := extract(root, f, c); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf(idioma.T("no se pudo sacar %s de la copia: %w"), f.Name, err)
		}
	}
	return main, nil
}

func extract(root *os.Root, f *zip.File, c *counter) error {
	name := filepath.FromSlash(f.Name)
	if !filepath.IsLocal(name) {
		return errors.New(idioma.T("ruta no permitida"))
	}
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(io.MultiWriter(out, c), in); err != nil { // comprueba tambien el CRC
		out.Close()
		return err
	}
	return out.Close()
}

// mainWorld elige el mundo principal: Paper guarda ademas nombre_nether y nombre_the_end.
func mainWorld(names []string) string {
	main := ""
	for _, n := range names {
		if main == "" || strings.HasPrefix(main, n) {
			main = n
		}
	}
	for _, n := range names {
		if n != main && n != main+"_nether" && n != main+"_the_end" {
			return ""
		}
	}
	return main
}
