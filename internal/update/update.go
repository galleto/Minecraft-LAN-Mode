// Package update busca versiones nuevas de la app y la cambia por ellas.
//
// Nada se toca hasta que la descarga paso la verificacion y el programa nuevo abre en
// este equipo; si el cambio falla a medias, vuelve lo que habia.
package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/java"
	"github.com/galleto/CraftEnCasa/internal/version"
)

// Page es donde se descarga a mano.
const Page = "https://github.com/galleto/CraftEnCasa/releases/latest"

// Every es cada cuanto se vuelve a mirar con la app abierta.
const Every = 12 * time.Hour

const (
	oldDir   = ".craftencasa-anterior" // la version de antes, hasta que la nueva abre
	stageDir = ".craftencasa-nueva-"
)

// api se cambia al compilar en las pruebas.
var api = "https://api.github.com/repos/galleto/CraftEnCasa/releases?per_page=30"

// ErrFolder sale cuando la carpeta de la app no deja escribir.
var ErrFolder = idioma.Error("la app no puede actualizarse en esta carpeta. Muévela a otra, como Documentos, y ábrela de nuevo")

// self se calcula al arrancar: en Linux la ruta cambia al mover el programa.
var self = func() string {
	p, err := os.Executable()
	if err == nil {
		p, err = filepath.EvalSymlinks(p)
	}
	if err != nil {
		return ""
	}
	return p
}()

// Release es una version mas nueva que esta.
type Release struct {
	Tag  string
	news []news // de la mas nueva a la mas vieja
	file download.File
}

type news struct{ tag, body string }

type remote struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Body       string `json:"body"`
	Assets     []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func assetName(goos, arch string) string {
	switch {
	case goos == "windows" && arch == "amd64":
		return "CraftEnCasa-Windows.exe"
	case goos == "linux" && arch == "amd64":
		return "CraftEnCasa-Linux.tar.gz"
	case goos == "darwin":
		return "CraftEnCasa-macOS.tar.gz"
	}
	return ""
}

// Check devuelve la version mas nueva, o nil si ya se tiene. Las marcadas en GitHub como
// de prueba no cuentan. Una app compilada a mano no se actualiza.
func Check(ctx context.Context) (*Release, error) {
	name := assetName(runtime.GOOS, runtime.GOARCH)
	if _, ok := parse(version.Version); !ok || name == "" || self == "" {
		return nil, nil
	}
	var all []remote
	if err := download.JSON(ctx, api, &all); err != nil {
		return nil, err
	}
	return pick(all, version.Version, name), nil
}

func pick(all []remote, current, name string) *Release {
	all = slices.DeleteFunc(all, func(r remote) bool {
		return r.Draft || r.Prerelease || !newer(r.Tag, current)
	})
	slices.SortFunc(all, func(a, b remote) int {
		if newer(a.Tag, b.Tag) {
			return -1
		}
		return 1
	})
	var out *Release
	for _, r := range all {
		if out == nil {
			for _, a := range r.Assets {
				if hash, ok := strings.CutPrefix(a.Digest, "sha256:"); ok && a.Name == name {
					out = &Release{Tag: r.Tag, file: download.File{URL: a.URL, Label: "CraftEnCasa " + r.Tag, HashAlgo: "sha256", Hash: hash}}
				}
			}
		}
		if out != nil {
			out.news = append(out.news, news{r.Tag, r.Body})
		}
	}
	return out
}

var tagRE = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([a-z]+)\.?(\d*))?$`)

type number struct {
	n     [3]int
	label string // vacio en una version final
	pre   int
}

func parse(tag string) (number, bool) {
	m := tagRE.FindStringSubmatch(tag)
	if m == nil {
		return number{}, false
	}
	v := number{label: m[4]}
	for i := range v.n {
		v.n[i], _ = strconv.Atoi(m[i+1])
	}
	v.pre, _ = strconv.Atoi(m[5])
	return v, true
}

// newer dice si a es posterior a b: v1.3.0-beta < v1.3.0-beta2 < v1.3.0-beta10 < v1.3.0.
func newer(a, b string) bool {
	x, ok := parse(a)
	y, ok2 := parse(b)
	if !ok || !ok2 {
		return false
	}
	if c := slices.Compare(x.n[:], y.n[:]); c != 0 {
		return c > 0
	}
	if x.label != y.label {
		return x.label == "" || y.label != "" && x.label > y.label
	}
	return x.pre > y.pre
}

// Notes son los cambios desde la version que se tiene, en el idioma de la app. Salen de
// la parte "Novedades" (o "What's new") de cada Release; vacio si ninguna la trae.
func (r *Release) Notes() string {
	var out []string
	for _, n := range r.news {
		text := section(n.body, "What's new")
		if es := section(n.body, "Novedades"); !idioma.English() && es != "" || text == "" {
			text = es
		}
		if text == "" {
			continue
		}
		if len(r.news) > 1 {
			text = n.tag + "\n" + text
		}
		out = append(out, text)
	}
	return strings.Join(out, "\n\n")
}

var linkRE = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)

// section saca el texto bajo un titulo de Markdown, sin sus marcas.
func section(body, title string) string {
	var out []string
	in := false
	for l := range strings.SplitSeq(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(l, "#") {
			in = strings.EqualFold(strings.TrimSpace(strings.TrimLeft(l, "#")), title)
			continue
		}
		if !in {
			continue
		}
		if rest, ok := strings.CutPrefix(l, "- "); ok {
			l = "• " + rest
		}
		out = append(out, strings.NewReplacer("**", "", "`", "").Replace(linkRE.ReplaceAllString(l, "$1")))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// root es lo que se cambia entero: el .app en macOS, el programa en los demas.
func root(exe string) string {
	if app := filepath.Dir(filepath.Dir(filepath.Dir(exe))); strings.HasSuffix(app, ".app") {
		return app
	}
	return exe
}

// Install descarga la version, comprueba que abre y la pone en el lugar de esta. La que
// esta abierta sigue funcionando hasta que se cierre.
func (r *Release) Install(ctx context.Context, p download.Progress) error {
	target := root(self)
	dir, base := filepath.Dir(target), filepath.Base(target)
	stage, err := os.MkdirTemp(dir, stageDir)
	if err != nil {
		return ErrFolder
	}
	defer os.RemoveAll(stage)

	from := stage
	if runtime.GOOS == "windows" {
		err = download.Fetch(ctx, r.file, filepath.Join(stage, base), p)
	} else {
		pack := filepath.Join(stage, "paquete.tar.gz")
		if err = download.Fetch(ctx, r.file, pack, p); err == nil {
			from = filepath.Join(stage, "nueva")
			if err = os.Mkdir(from, 0o755); err == nil {
				err = java.Extract(pack, from)
			}
			from = filepath.Join(from, "CraftEnCasa")
		}
	}
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(dir, self)
	if err != nil {
		return err
	}
	if err := try(ctx, filepath.Join(from, rel), r.Tag); err != nil {
		return err
	}

	// Con su lanzador al lado es la carpeta completa; si no, alguien movio solo el programa.
	names := []string{base}
	if exists(filepath.Join(dir, "start.sh")) || exists(filepath.Join(dir, "start.command")) {
		entries, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Name() != base {
				names = append(names, e.Name())
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return swap(from, dir, names)
}

// try abre el programa nuevo solo para que diga su version.
func try(ctx context.Context, exe, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute) // un antivirus puede tardar en revisarlo
	defer cancel()
	c := exec.CommandContext(ctx, exe, "-version")
	hide(c)
	out, err := c.Output()
	if ctx.Err() == context.Canceled {
		return ctx.Err()
	}
	if err != nil || strings.TrimSpace(string(out)) != "CraftEnCasa "+tag {
		return errors.New(idioma.T("la versión nueva no abre en este equipo, así que sigues con la que tenías"))
	}
	return nil
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// swap cambia cada cosa de dir por la de from, o deja todo como estaba.
func swap(from, dir string, names []string) (err error) {
	old := filepath.Join(dir, oldDir)
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Mkdir(old, 0o755); err != nil {
		return ErrFolder
	}
	var undo []func() error
	defer func() {
		if err == nil {
			return
		}
		ok := true
		for _, fn := range slices.Backward(undo) {
			ok = fn() == nil && ok
		}
		if ok {
			os.RemoveAll(old)
			err = fmt.Errorf(idioma.T("no se pudo cambiar la app, así que sigues con la que tenías: %w"), err)
		} else {
			err = fmt.Errorf(idioma.T("la actualización quedó a medias. Descarga la app otra vez; tus servidores y mundos están bien: %w"), err)
		}
	}()
	for _, n := range names {
		here, kept := filepath.Join(dir, n), filepath.Join(old, n)
		if exists(here) {
			if err := os.Rename(here, kept); err != nil {
				return err
			}
			undo = append(undo, func() error { return os.Rename(kept, here) })
		}
		fresh := filepath.Join(from, n)
		if err := os.Rename(fresh, here); err != nil {
			return err
		}
		undo = append(undo, func() error { return os.Rename(here, fresh) })
	}
	return nil
}

// Clean borra la version anterior cuando esta ya abrio. En Windows no se puede mientras
// la otra termina de cerrarse, por eso insiste un poco.
func Clean() {
	if _, ok := parse(version.Version); !ok || self == "" {
		return
	}
	dir := filepath.Dir(root(self))
	for range 20 {
		if os.RemoveAll(filepath.Join(dir, oldDir)) == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	left, _ := filepath.Glob(filepath.Join(dir, stageDir+"*")) // de una actualizacion cortada
	for _, p := range left {
		if i, err := os.Stat(p); err == nil && time.Since(i.ModTime()) > time.Hour {
			os.RemoveAll(p)
		}
	}
}

// Restart abre la version recien puesta, aparte de esta, que debe cerrarse ya.
func Restart() error {
	c := exec.Command(self, os.Args[1:]...)
	if app := root(self); app != self {
		c = exec.Command("open", append([]string{"-n", app, "--args"}, os.Args[1:]...)...)
	}
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}
