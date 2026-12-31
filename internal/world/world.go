package world

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Info es lo que se sabe de un mundo antes de importarlo.
type Info struct {
	Name        string
	Version     string // vacia en mundos anteriores a la 1.9
	DataVersion int    // numero interno, comparable entre versiones; 0 si no consta
	Gamemode    string // vacios si el mundo no lo dice
	Difficulty  string
	Hardcore    bool
	Mods        []string // señales de que usa mods
	ServerType  string   // "Paper", "Spigot"... si viene de uno de esos servidores
	HasOwner    bool     // trae los datos de su dueño
	NoDims      bool     // viene de Paper y no se encuentran su Nether ni su End
	Size        int64
	Files       int
}

// World es un mundo de origen: una carpeta o un .zip. Solo se lee.
type World struct {
	Info
	Path string

	fsys  fs.FS
	dims  map[string]fs.FS // "DIM-1" y "DIM1" si estan en carpetas aparte, como en Paper
	close func() error
	owner compound // datos del dueño; nil si no hay
	id    string   // identificador del dueño en el mundo original
}

func (w *World) Close() error {
	if w.close == nil {
		return nil
	}
	return w.close()
}

// CleanPath entiende rutas pegadas o arrastradas a la terminal.
func CleanPath(p string) string {
	p = strings.TrimSpace(p)
	if len(p) > 1 && (p[0] == '"' || p[0] == '\'') && p[len(p)-1] == p[0] {
		p = p[1 : len(p)-1]
	}
	if strings.HasPrefix(p, "file://") {
		if u, err := url.Parse(p); err == nil {
			p = u.Path
			if runtime.GOOS == "windows" {
				p = strings.TrimPrefix(p, "/")
			}
		}
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + p[1:]
		}
	}
	if _, err := os.Stat(p); err != nil && runtime.GOOS != "windows" {
		// Algunas terminales escriben "Mi\ mundo" al arrastrar.
		if q := regexp.MustCompile(`\\(.)`).ReplaceAllString(p, "$1"); q != p {
			if _, err := os.Stat(q); err == nil {
				p = q
			}
		}
	}
	return p
}

// Open comprueba que p sea un mundo de Java valido: su carpeta, su level.dat o un .zip.
func Open(p string) (*World, error) {
	p = CleanPath(p)
	if !filepath.IsAbs(p) {
		return nil, errors.New(idioma.T("escribe la ruta completa de la carpeta o del .zip"))
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, fmt.Errorf(idioma.T("no se encuentra %s"), p)
	}
	if !st.IsDir() && filepath.Base(p) == "level.dat" {
		p = filepath.Dir(p)
		if st, err = os.Stat(p); err != nil {
			return nil, err
		}
	}
	w := &World{Path: p}
	name := filepath.Base(p)
	switch {
	case st.IsDir():
		if locked(filepath.Join(p, "session.lock")) {
			return nil, errors.New(idioma.T("ese mundo está abierto ahora mismo; sal de él en Minecraft y vuelve a intentarlo"))
		}
		w.fsys = os.DirFS(p)
		w.findDims(os.DirFS(filepath.Dir(p)), filepath.Base(p))
	case strings.EqualFold(filepath.Ext(p), ".zip"):
		z, err := zip.OpenReader(p)
		if err != nil {
			return nil, errors.New(idioma.T("el .zip está dañado o no es un .zip de verdad"))
		}
		w.close = z.Close
		for _, f := range z.File { // algunos programas de Windows separan con "\\"
			f.Name = strings.ReplaceAll(f.Name, `\`, "/")
		}
		dir, err := findInZip(&z.Reader)
		if err == nil {
			w.fsys, err = fs.Sub(z, dir)
			if parent, perr := fs.Sub(z, path.Dir(dir)); perr == nil && dir != "." {
				w.findDims(parent, path.Base(dir))
			}
		}
		if err != nil {
			z.Close()
			return nil, err
		}
		name = strings.TrimSuffix(name, filepath.Ext(name))
		if dir != "." {
			name = path.Base(dir)
		}
	default:
		return nil, errors.New(idioma.T("tiene que ser la carpeta del mundo o un .zip"))
	}
	if err := w.inspect(name); err != nil {
		w.Close()
		return nil, err
	}
	return w, nil
}

// findInZip busca la carpeta que contiene level.dat, este o no dentro de otra.
func findInZip(z *zip.Reader) (string, error) {
	var found []string
	best := 1 << 30
	err := fs.WalkDir(z, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != "level.dat" {
			return nil
		}
		dir := path.Dir(p)
		depth := 0
		if dir != "." {
			depth = strings.Count(dir, "/") + 1
		}
		if depth < best {
			best, found = depth, nil
		}
		if depth == best {
			found = append(found, dir)
		}
		return nil
	})
	switch {
	case err != nil:
		return "", errors.New(idioma.T("el .zip está dañado"))
	case len(found) == 0:
		return "", errors.New(idioma.T("en ese .zip no hay ningún mundo de Minecraft Java (falta level.dat)"))
	case len(found) > 1:
		// Paper guarda aparte el Nether y el End: siguen siendo un solo mundo.
		main := slices.MinFunc(found, func(a, b string) int { return len(a) - len(b) })
		if !slices.ContainsFunc(found, func(d string) bool { return d != main && d != main+netherSuffix && d != main+endSuffix }) {
			return main, nil
		}
		return "", errors.New(idioma.T("ese .zip trae varios mundos; descomprímelo y elige la carpeta de uno"))
	}
	return found[0], nil
}

const (
	netherSuffix = "_nether"
	endSuffix    = "_the_end"
)

// SplitDims son las carpetas que usa Paper antes de la 26.1 y la que les toca dentro
// del mundo en los demas servidores y en el juego.
var SplitDims = map[string]string{netherSuffix: "DIM-1", endSuffix: "DIM1"}

// findDims busca junto al mundo name las dimensiones que Paper guarda aparte.
func (w *World) findDims(parent fs.FS, name string) {
	for suffix, dim := range SplitDims {
		if entries, err := fs.ReadDir(w.fsys, dim); err == nil && len(entries) > 0 {
			continue // ya estan dentro
		}
		if sub, err := fs.Sub(parent, name+suffix+"/"+dim); err == nil {
			if st, err := fs.Stat(sub, "."); err == nil && st.IsDir() {
				if w.dims == nil {
					w.dims = map[string]fs.FS{}
				}
				w.dims[dim] = sub
			}
		}
	}
}

// IsWorld mira por encima si una carpeta parece un mundo, para señalarla en listas.
func IsWorld(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, "level.dat"))
	return err == nil && st.Mode().IsRegular()
}

func (w *World) inspect(name string) error {
	f, err := w.fsys.Open("level.dat")
	if err != nil {
		return errors.New(idioma.T("ahí no hay un mundo de Minecraft Java: falta level.dat"))
	}
	head := make([]byte, 8)
	n, _ := io.ReadFull(f, head)
	f.Close()
	if st, err := fs.Stat(w.fsys, "db"); err == nil && st.IsDir() || isBedrock(head[:n]) {
		return errors.New(idioma.T("es un mundo de Minecraft Bedrock; solo se pueden importar mundos de Java"))
	}
	root, err := w.readNBT("level.dat")
	if err != nil {
		return errors.New(idioma.T("el level.dat de ese mundo está dañado"))
	}
	data := root.compound("Data")
	if data == nil {
		return errors.New(idioma.T("el level.dat no es de un mundo de Minecraft Java"))
	}

	w.Name = data.string("LevelName")
	if strings.TrimSpace(w.Name) == "" || w.Name == "world" {
		w.Name = name
	}
	w.Version = data.compound("Version").string("Name")
	w.DataVersion, _ = data.int("DataVersion")
	if m, ok := data.int("GameType"); ok && m >= 0 && m <= 3 {
		w.Gamemode = [...]string{"survival", "creative", "adventure", "spectator"}[m]
	}
	if d, ok := data.int("Difficulty"); ok && d >= 0 && d <= 3 {
		w.Difficulty = [...]string{"peaceful", "easy", "normal", "hard"}[d]
	}
	h, _ := data.int("hardcore")
	if d := data.compound("difficulty_settings"); d != nil { // desde la 26.1
		w.Difficulty = d.string("difficulty")
		h, _ = d.int("hardcore")
	}
	w.Hardcore = h == 1
	w.detectMods(root, data)
	if err := w.findOwner(data); err != nil {
		return err
	}
	inside := func(dir string) bool { _, err := fs.Stat(w.fsys, dir); return err == nil }
	w.NoDims = w.ServerType != "" && len(w.dims) == 0 && !inside("DIM-1") && !inside("DIM1") && !inside("dimensions/minecraft/the_nether")
	return w.each(func(_ fs.FS, p, _ string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf(idioma.T("no se puede leer todo el mundo: %w"), err)
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			w.Size += info.Size()
			w.Files++
		}
		return nil
	})
}

// each recorre el mundo y sus dimensiones aparte. dst es el sitio de cada archivo en
// un mundo normal.
func (w *World) each(fn func(fsys fs.FS, p, dst string, d fs.DirEntry, err error) error) error {
	err := fs.WalkDir(w.fsys, ".", func(p string, d fs.DirEntry, err error) error { return fn(w.fsys, p, p, d, err) })
	for dim, sub := range w.dims {
		if err != nil {
			return err
		}
		err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error { return fn(sub, p, path.Join(dim, p), d, err) })
	}
	return err
}

// isBedrock reconoce el level.dat de Bedrock: version y tamaño antes de los datos.
func isBedrock(head []byte) bool {
	return len(head) == 8 && head[0] != tagCompound && head[0] != 0x1f && binary.LittleEndian.Uint32(head) < 64
}

func (w *World) readNBT(name string) (compound, error) {
	f, err := w.fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readNBT(f)
}

var serverBrands = []string{"paper", "spigot", "craftbukkit", "purpur", "folia", "pufferfish"}

func (w *World) detectMods(root, data compound) {
	add := func(s string) {
		if s != "" && !slices.Contains(w.Mods, s) {
			w.Mods = append(w.Mods, s)
		}
	}
	for _, b := range data.strings("ServerBrands") {
		switch {
		case b == "vanilla":
		case slices.Contains(serverBrands, strings.ToLower(b)):
			w.ServerType = b
		default:
			add(b)
		}
	}
	for _, p := range data.compound("DataPacks").strings("Enabled") {
		// "vanilla" y "file/..." son normales; Fabric y Forge añaden los suyos.
		if id, _, _ := strings.Cut(p, ":"); slices.Contains([]string{"mod", "fabric", "forge", "neoforge", "quilt"}, id) || strings.HasPrefix(p, "mod/") {
			add(p)
		}
	}
	for _, k := range []string{"fml", "FML", "forge", "neoforge"} {
		if _, ok := root.get(k); ok {
			add("Forge")
		}
	}
	// Las dimensiones de un datapack tambien salen aqui, por eso es solo una señal.
	entries, _ := fs.ReadDir(w.fsys, "dimensions")
	for _, e := range entries {
		if e.IsDir() && e.Name() != "minecraft" {
			add(idioma.T("dimensión de ") + e.Name())
		}
	}
	if m, _ := data.int("WasModded"); m == 1 && len(w.Mods) == 0 && w.ServerType == "" {
		add(idioma.T("Minecraft modificado"))
	}
}

// CopyTo copia el mundo en dst, que no debe existir. No copia enlaces: podrian
// apuntar a cualquier sitio del disco.
func (w *World) CopyTo(ctx context.Context, dst string, progress func(done, total int64)) error {
	if err := os.Mkdir(dst, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	c := &copier{ctx: ctx, total: w.Size, report: progress}
	return w.each(func(fsys fs.FS, p, to string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if to == "." || to == "session.lock" {
			return nil
		}
		if d.IsDir() {
			return root.MkdirAll(filepath.FromSlash(to), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := root.OpenFile(filepath.FromSlash(to), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(io.MultiWriter(out, c), in); err != nil {
			out.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf(idioma.T("copiando %s: %w"), p, err)
		}
		return out.Close()
	})
}

type copier struct {
	ctx         context.Context
	done, total int64
	last        time.Time
	report      func(done, total int64)
}

func (c *copier) Write(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	c.done += int64(len(b))
	if c.report != nil && time.Since(c.last) > 100*time.Millisecond {
		c.last = time.Now()
		c.report(c.done, c.total)
	}
	return len(b), nil
}

// InUse indica si un Minecraft tiene abierto el mundo de esa carpeta.
func InUse(dir string) bool { return locked(filepath.Join(dir, "session.lock")) }
