package provider

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Un modpack tambien puede venir en un archivo: un .mrpack de Modrinth, o el "Server Pack"
// .zip que publican los autores en CurseForge, con los mods dentro. Cada autor arma el
// suyo a su manera, asi que el tipo y la version se buscan en varios sitios.

// PackIndex es el archivo que lleva la lista de mods de un .mrpack.
const PackIndex = "modrinth.index.json"

// ErrClientPack: es el modpack de los jugadores, sin los mods dentro.
var ErrClientPack = idioma.Error("ese es el modpack para jugar, y no trae los mods dentro. Para el servidor hace falta el \"Server Pack\": en CurseForge, entra al modpack, abre Files, elige la versión y búscalo en Additional Files")

var errNotPack = idioma.Error("ese archivo no parece un modpack: no tiene una carpeta mods con archivos .jar")

// OpenPack reconoce el modpack de un archivo y comprueba que esta app puede instalarlo.
func OpenPack(ctx context.Context, file string) (Pack, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return Pack{}, errors.New(idioma.T("el archivo está dañado o incompleto. Vuelve a descargarlo"))
	}
	defer z.Close()
	p, err := readPack(&z.Reader)
	if err != nil {
		return Pack{}, err
	}
	name := strings.TrimSuffix(path.Base(strings.ReplaceAll(file, "\\", "/")), path.Ext(file))
	p.Title, p.Path = cmp.Or(p.Title, name), file
	prov, err := Get(p.ServerType)
	if err != nil {
		return Pack{}, err
	}
	all, err := prov.Versions(ctx, false)
	if err != nil {
		return Pack{}, err
	}
	if _, ok := Find(all, p.Game); !ok {
		return Pack{}, fmt.Errorf(idioma.T("ese modpack es para %s %s, y esta app no puede instalar esa versión"), prov.Name(), p.Game)
	}
	return p, nil
}

// LooksLikePack distingue un modpack de otro .zip, sin internet.
func LooksLikePack(file string) bool {
	z, err := zip.OpenReader(file)
	if err != nil {
		return false
	}
	defer z.Close()
	_, jars := PackRoot(&z.Reader)
	return len(jars) > 0 || slices.ContainsFunc(z.File, func(f *zip.File) bool { return f.Name == PackIndex || f.Name == "manifest.json" })
}

func readPack(z *zip.Reader) (Pack, error) {
	for _, f := range z.File {
		if f.Name == PackIndex {
			b, err := readSmall(f)
			if err != nil {
				return Pack{}, err
			}
			p, err := readIndex(b)
			p.Missing = packMissing(z)
			return p, err
		}
	}
	root, jars := PackRoot(z)
	var d detected
	for _, f := range z.File {
		rel, ok := strings.CutPrefix(f.Name, root)
		if !ok {
			rel = f.Name
		}
		d.scan(rel)
		if strings.Contains(rel, "/") || f.UncompressedSize64 > 512<<10 {
			continue
		}
		switch strings.ToLower(path.Ext(rel)) {
		case ".json":
			if rel != "manifest.json" {
				continue
			}
			b, err := readSmall(f)
			if err != nil {
				return Pack{}, err
			}
			if files := d.manifest(b); 2*len(jars) < files {
				return Pack{}, ErrClientPack
			}
		case ".txt", ".sh", ".bat", ".cmd", ".ps1", ".cfg", ".yaml", ".yml", ".toml":
			if b, err := readSmall(f); err == nil {
				d.scan(string(b))
				d.settings(string(b))
			}
		}
	}
	if len(jars) == 0 {
		return Pack{}, errNotPack
	}
	d.fromMods(jars)
	if d.kind == "" || d.game == "" {
		return Pack{}, errors.New(idioma.T("no se pudo saber para qué versión de Minecraft es ese modpack"))
	}
	return Pack{Title: d.title, Version: d.version, ServerType: d.kind, Game: d.game, Loader: d.loader}, nil
}

// PackRoot busca donde esta la carpeta mods: a veces todo va dentro de otra carpeta.
func PackRoot(z *zip.Reader) (root string, jars []*zip.File) {
	found := map[string][]*zip.File{}
	for _, f := range z.File {
		dir := path.Dir(f.Name)
		if path.Base(dir) == "mods" && strings.EqualFold(path.Ext(f.Name), ".jar") {
			r := strings.TrimSuffix(dir, "mods")
			found[r] = append(found[r], f)
		}
	}
	for r, list := range found {
		if len(list) > len(jars) || len(list) == len(jars) && len(r) < len(root) {
			root, jars = r, list
		}
	}
	return root, jars
}

func readSmall(f *zip.File) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 32<<20))
}

func readIndex(b []byte) (Pack, error) {
	var x struct {
		Name         string
		Version      string `json:"versionId"`
		Dependencies map[string]string
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return Pack{}, err
	}
	p := Pack{Title: x.Name, Version: x.Version, Game: x.Dependencies["minecraft"]}
	for _, k := range [][2]string{{"neoforge", "neoforge"}, {"forge", "forge"}, {"fabric-loader", "fabric"}, {"quilt-loader", "quilt"}} {
		if v := x.Dependencies[k[0]]; v != "" {
			p.ServerType, p.Loader = k[1], v
			break
		}
	}
	if p.Game == "" || p.ServerType == "" {
		return Pack{}, errors.New(idioma.T("no se pudo saber para qué versión de Minecraft es ese modpack"))
	}
	return p, nil
}

// detected junta lo que se va sabiendo; lo primero que se encuentra manda.
type detected struct{ title, version, kind, game, loader string }

const gameRE = `(1\.\d{1,2}(?:\.\d{1,2})?|2\d\.\d{1,2}(?:\.\d{1,2})?)`

var (
	forgeName   = regexp.MustCompile(`(?:minecraftforge/forge/|\bforge-)` + gameRE + `-(\d+(?:\.\d+)+)`)
	neoName     = regexp.MustCompile(`(?:neoforged/neoforge/|\bneoforge-)(\d+\.\d+\.\d+(?:\.\d+)?(?:-beta)?)`)
	fabricName  = regexp.MustCompile(`\bfabric-server-mc\.` + gameRE + `-loader\.(\d+(?:\.\d+)+)`)
	vanillaName = regexp.MustCompile(`\bminecraft_server[.-]` + gameRE + `\.jar`)
	// Los .jar de mods suelen llevar la version del juego en el nombre.
	gameInName = regexp.MustCompile(`(?:^|[^\d.])` + gameRE + `(?:[^\d.]|\.(?:\D|$)|$)`)

	setting = regexp.MustCompile(`(?im)^[ \t]*(?:set[ \t]+|export[ \t]+|\$)?["']?([a-z_]+)["']?[ \t]*[=:][ \t]*["']?([a-z0-9.\-]+)`)
)

func (d *detected) set(kind, game, loader string) {
	if d.kind == "" {
		d.kind = kind
	}
	if d.kind == kind {
		d.game, d.loader = cmp.Or(d.game, game), cmp.Or(d.loader, loader)
	}
}

// scan busca nombres de instaladores y bibliotecas en una ruta o un texto.
func (d *detected) scan(s string) {
	if m := neoName.FindStringSubmatch(s); m != nil {
		d.set("neoforge", neoGame(m[1]), m[1])
	}
	if m := forgeName.FindStringSubmatch(s); m != nil {
		d.set("forge", m[1], m[2])
	}
	if m := fabricName.FindStringSubmatch(s); m != nil {
		d.set("fabric", m[1], m[2])
	}
	if m := vanillaName.FindStringSubmatch(s); m != nil {
		d.game = cmp.Or(d.game, m[1])
	}
}

// settings entiende las variables de los scripts de inicio.
func (d *detected) settings(s string) {
	kind, game, loader := "", "", ""
	for _, m := range setting.FindAllStringSubmatch(s, -1) {
		v := strings.ToLower(m[2])
		switch strings.ReplaceAll(strings.ToLower(m[1]), "_", "") {
		case "minecraftversion", "mcversion", "mcver":
			if gameOnly.MatchString(v) {
				game = cmp.Or(game, v)
			}
		case "modloader", "loadertype", "loader":
			if slices.Contains([]string{"forge", "neoforge", "fabric", "quilt"}, v) {
				kind = cmp.Or(kind, v)
			}
		case "modloaderversion", "loaderversion":
			loader = cmp.Or(loader, v)
		case "forgeversion", "forgever":
			kind, loader = cmp.Or(kind, "forge"), cmp.Or(loader, v)
		case "neoforgeversion":
			kind, loader = cmp.Or(kind, "neoforge"), cmp.Or(loader, v)
		}
	}
	if g, l, ok := strings.Cut(loader, "-"); ok && gameOnly.MatchString(g) { // 1.20.1-47.2.0
		game, loader = cmp.Or(game, g), l
	}
	// "loader_version" tambien puede ser la del propio script: las de Forge empiezan en 10.
	if major, _, _ := strings.Cut(loader, "."); !numbers.MatchString(loader) || kind != "fabric" && kind != "quilt" && len(major) < 2 {
		loader = ""
	}
	if kind == "neoforge" && game == "" {
		game = neoGame(loader)
	}
	if kind != "" {
		d.set(kind, game, loader)
	} else {
		d.game = cmp.Or(d.game, game)
	}
}

var (
	gameOnly = regexp.MustCompile(`^` + gameRE + `$`)
	numbers  = regexp.MustCompile(`^\d+(\.\d+)+(-beta)?$`)
)

// manifest lee el archivo de CurseForge y devuelve cuantos mods pide.
func (d *detected) manifest(b []byte) int {
	var x struct {
		Name, Version string
		Minecraft     struct {
			Version string
			Loaders []struct{ ID string } `json:"modLoaders"`
		}
		Files []struct{}
	}
	if json.Unmarshal(b, &x) != nil {
		return 0
	}
	d.title, d.version = x.Name, x.Version
	if len(x.Minecraft.Loaders) > 0 && gameOnly.MatchString(x.Minecraft.Version) {
		kind, loader, _ := strings.Cut(x.Minecraft.Loaders[0].ID, "-")
		loader = strings.TrimPrefix(loader, x.Minecraft.Version+"-")
		if slices.Contains([]string{"forge", "neoforge", "fabric", "quilt"}, kind) {
			d.kind, d.game, d.loader = kind, x.Minecraft.Version, loader // es quien mejor lo sabe
		}
	}
	return len(x.Files)
}

// fromMods completa lo que falte con lo que dicen los propios mods.
func (d *detected) fromMods(jars []*zip.File) {
	if d.kind == "" {
		votes, seen := map[string]int{}, 0
		for _, f := range jars {
			if seen == 25 {
				break
			}
			if f.UncompressedSize64 > 8<<20 {
				continue
			}
			b, err := readSmall(f)
			if err != nil {
				continue
			}
			in, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if err != nil {
				continue
			}
			seen++
			for _, x := range in.File {
				switch x.Name {
				case "META-INF/neoforge.mods.toml":
					votes["neoforge"]++
				case "META-INF/mods.toml", "mcmod.info":
					votes["forge"]++
				case "fabric.mod.json":
					votes["fabric"]++
				case "quilt.mod.json":
					votes["quilt"]++
				}
			}
		}
		d.kind = most(votes)
	}
	if d.game == "" {
		votes := map[string]int{}
		for _, f := range jars {
			if m := gameInName.FindStringSubmatch(path.Base(f.Name)); m != nil {
				votes[m[1]]++
			}
		}
		if g := most(votes); votes[g] >= max(2, len(jars)/5) { // uno suelto puede ser la version del mod
			d.game = g
		}
	}
}

// most devuelve lo mas votado; si empatan, siempre lo mismo.
func most(votes map[string]int) string {
	best := ""
	for k, n := range votes {
		if n > votes[best] || n == votes[best] && k > best {
			best = k
		}
	}
	return best
}

// neoGame saca la version del juego de una de NeoForge: 21.1.200 es para la 1.21.1.
func neoGame(v string) string {
	for game := range pickNeo([]string{v}) {
		return game
	}
	return ""
}

// ResolveFor es Resolve, pero con el cargador que pide el modpack si es mas nuevo que el
// recomendado. Uno mas viejo no se usa: puede tener fallos ya corregidos.
func ResolveFor(ctx context.Context, p Provider, version, loader string) (Build, error) {
	if p.ID() == "forge" && numbers.MatchString(loader) {
		promos, err := forgeBuilds(ctx)
		if err != nil {
			return Build{}, err
		}
		if newerBuild(loader, cmp.Or(promos[version+"-recommended"], promos[version+"-latest"])) {
			if b, err := forgeInstaller(ctx, version, loader); err == nil || ctx.Err() != nil {
				return b, err
			}
		}
	}
	return p.Resolve(ctx, version)
}

func newerBuild(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		n, _ := strconv.Atoi(x[i])
		m, _ := strconv.Atoi(y[i])
		if n != m {
			return n > m
		}
	}
	return len(x) > len(y)
}

// Checker es un mod que algunos autores meten en Modrinth cuando su modpack esta
// incompleto: al iniciar abre una ventana y una pestaña por cada mod que falta.
const Checker = "missingmodschecker"

const CheckerList = "config/missing_mods_checker.json"

// Gap es un mod que el modpack necesita y no trae.
type Gap struct {
	Name string `json:"displayName"`
	File string `json:"pattern"`
	Dir  string `json:"destination"`
}

// Gaps lee la lista; los recursos y texturas que falten no impiden jugar.
func Gaps(b []byte) []Gap {
	var all []Gap
	if json.Unmarshal(b, &all) != nil {
		return nil
	}
	return slices.DeleteFunc(all, func(g Gap) bool { return g.File == "" || g.Dir != "mods" })
}

// packMissing mira si a un .mrpack le faltan mods, segun su propio autor.
func packMissing(z *zip.Reader) []string {
	var gaps []Gap
	checker := false
	have := map[string]bool{}
	for _, f := range z.File {
		name := f.Name
		for _, dir := range []string{"overrides/", "server-overrides/"} {
			rel, ok := strings.CutPrefix(name, dir)
			if !ok {
				continue
			}
			have[strings.ToLower(path.Base(rel))] = true
			checker = checker || path.Dir(rel) == "mods" && strings.HasPrefix(strings.ToLower(path.Base(rel)), Checker)
			if rel == CheckerList {
				if b, err := readSmall(f); err == nil {
					gaps = Gaps(b)
				}
			}
		}
	}
	for _, f := range z.File {
		if f.Name == PackIndex {
			var x struct{ Files []struct{ Path string } }
			if b, err := readSmall(f); err == nil && json.Unmarshal(b, &x) == nil {
				for _, m := range x.Files {
					base := strings.ToLower(path.Base(m.Path))
					have[base] = true
					checker = checker || strings.HasPrefix(base, Checker)
				}
			}
		}
	}
	if !checker {
		return nil
	}
	var out []string
	for _, g := range gaps {
		if !have[strings.ToLower(g.File)] {
			out = append(out, g.Name)
		}
	}
	return out
}

// PeekPack mira dentro de un modpack de Modrinth antes de bajarlo. Si no se puede, no
// pasa nada: se vuelve a comprobar al instalarlo.
func PeekPack(ctx context.Context, p Pack) Pack {
	z, err := download.OpenZip(ctx, p.URL)
	if err != nil {
		return p
	}
	if x, err := readPack(z); err == nil {
		p.Missing = x.Missing
		if x.ServerType == p.ServerType && x.Game == p.Game {
			p.Loader = x.Loader
		}
	}
	return p
}
