package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Los plugins y mods se buscan en Modrinth: no pide cuenta y publica el hash de cada
// archivo y lo que necesita para funcionar.
var modrinthURL = "https://api.modrinth.com/v2"

const modrinthFiles = "cdn.modrinth.com"

// AddonKind es una clase de complemento que usa un tipo de servidor.
type AddonKind struct {
	Name, Many string   // "plugin", "plugins"
	Dir        string   // carpeta dentro del servidor
	Marks      []string // archivos que lleva dentro un .jar de esta clase
	loaders    []string
}

// AddonsFor devuelve lo que admite ese tipo de servidor; vacio si nada.
func AddonsFor(serverType string) []AddonKind {
	plugins := AddonKind{"plugin", "plugins", "plugins", []string{"paper-plugin.yml", "plugin.yml"}, []string{"paper", "spigot", "bukkit"}}
	mods := func(marks []string, loaders ...string) AddonKind {
		return AddonKind{"mod", "mods", "mods", marks, loaders}
	}
	neo := mods([]string{"META-INF/neoforge.mods.toml"}, "neoforge")
	switch serverType {
	case "paper":
		return []AddonKind{plugins}
	case "purpur":
		plugins.loaders = append(plugins.loaders, "purpur")
		return []AddonKind{plugins}
	case "fabric":
		return []AddonKind{mods([]string{"fabric.mod.json"}, "fabric")}
	case "quilt":
		return []AddonKind{mods([]string{"quilt.mod.json", "fabric.mod.json"}, "quilt", "fabric")}
	case "forge":
		return []AddonKind{mods([]string{"META-INF/mods.toml", "mcmod.info"}, "forge")}
	case "neoforge":
		// Hasta la 1.20.4 usaba el mismo archivo que Forge.
		return []AddonKind{mods([]string{"META-INF/neoforge.mods.toml", "META-INF/mods.toml"}, "neoforge")}
	case "arclight":
		plugins.loaders = []string{"spigot", "bukkit"}
		return []AddonKind{neo, plugins}
	}
	return nil
}

// AddonKindIn busca la clase que va en esa carpeta.
func AddonKindIn(serverType, dir string) (AddonKind, bool) {
	for _, k := range AddonsFor(serverType) {
		if k.Dir == dir {
			return k, true
		}
	}
	return AddonKind{}, false
}

// Topic es una categoria del catalogo.
type Topic struct{ ID, Label string }

// Topics son las categorias de Modrinth que ayudan a elegir.
func Topics(kind string) []Topic {
	if kind == "modpack" {
		return []Topic{{"", idioma.T("Populares")}, {"adventure", idioma.T("Aventura")}, {"technology", idioma.T("Tecnología")}, {"magic", idioma.T("Magia")}, {"quests", idioma.T("Misiones")}, {"combat", idioma.T("Combate")}, {"lightweight", idioma.T("Ligeros")}}
	}
	if kind == "plugin" {
		return []Topic{{"", idioma.T("Populares")}, {"management", idioma.T("Administrar")}, {"economy", idioma.T("Economía")}, {"minigame", idioma.T("Minijuegos")}, {"game-mechanics", idioma.T("Jugabilidad")}, {"social", "Social"}, {"optimization", idioma.T("Rendimiento")}}
	}
	return []Topic{{"", idioma.T("Populares")}, {"mobs", idioma.T("Criaturas")}, {"adventure", idioma.T("Aventura")}, {"technology", idioma.T("Tecnología")}, {"magic", idioma.T("Magia")}, {"decoration", idioma.T("Decoración")}, {"worldgen", idioma.T("Mundo")}, {"optimization", idioma.T("Rendimiento")}}
}

// Addon es un resultado de la busqueda.
type Addon struct {
	ID         string `json:"project_id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	About      string `json:"description"`
	Author     string `json:"author"`
	Downloads  int    `json:"downloads"`
	ClientSide string `json:"client_side"`

	Curse bool   `json:"-"` // es de CurseForge, no de Modrinth
	Pack  bool   `json:"-"` // es un modpack, entre resultados de mods
	Page  string `json:"-"` // su pagina; vacia: la de Modrinth
}

// ForEveryone indica que cada jugador tambien tiene que instalarlo.
func (a Addon) ForEveryone() bool { return a.ClientSide == "required" }

// SearchAddons busca lo que funciona con ese tipo de servidor y version. Sin texto
// devuelve lo mas descargado.
func SearchAddons(ctx context.Context, serverType, version string, q Query) ([]Addon, error) {
	kind, ok := AddonKindIn(serverType, q.Dir)
	if !ok {
		return nil, errors.New(idioma.T("este tipo de servidor no usa plugins ni mods"))
	}
	var loaders []string
	for _, l := range kind.loaders {
		loaders = append(loaders, "categories:"+l)
	}
	facets := [][]string{{"project_type:" + kind.Name}, loaders, {"versions:" + version},
		{"server_side:required", "server_side:optional", "server_side:unknown"}}
	if q.ServerOnly {
		facets = append(facets, []string{"client_side:optional", "client_side:unsupported"})
	}
	if q.Text == "" {
		facets = append(facets, []string{"categories!=library"}) // se instalan solas si hacen falta
	}
	return search(ctx, facets, q)
}

// Query es lo que se busca: un texto, una categoria o las dos cosas.
type Query struct {
	Dir, Text, Topic string
	ServerOnly       bool // solo lo que no obliga a los jugadores a instalar nada
}

func search(ctx context.Context, facets [][]string, q Query) ([]Addon, error) {
	if q.Topic != "" {
		facets = append(facets, []string{"categories:" + q.Topic})
	}
	b, err := json.Marshal(facets)
	if err != nil {
		return nil, err
	}
	v := url.Values{"limit": {"30"}, "index": {"relevance"}, "query": {q.Text}, "facets": {string(b)}}
	if q.Text == "" {
		v.Set("index", "downloads")
	}
	var r struct{ Hits []Addon }
	err = download.JSON(ctx, modrinthURL+"/search?"+v.Encode(), &r)
	return r.Hits, err
}

// AddonFile es un archivo concreto listo para bajar.
type AddonFile struct {
	download.File
	ID, Title, Version, Name string
	Needed                   bool // lo pide otro complemento
	ForEveryone              bool
	ServerOnly               bool // no hace nada en el Minecraft de un jugador
}

type modrinthVersion struct {
	Number string `json:"version_number"`
	Type   string `json:"version_type"`
	Files  []struct {
		URL, Filename string
		Primary       bool
		Hashes        struct{ SHA512 string }
	}
	Dependencies []struct {
		Project string `json:"project_id"`
		Version string `json:"version_id"`
		Type    string `json:"dependency_type"`
	}
}

// ErrNoAddon indica que no hay archivo para esa version de Minecraft.
var ErrNoAddon = idioma.Error("no hay versión compatible")

// ResolveAddon busca el archivo adecuado y todo lo que necesita. installed son los que
// ya estan en el servidor: no se repiten.
func ResolveAddon(ctx context.Context, serverType, version, dir, id string, installed map[string]bool) ([]AddonFile, error) {
	kind, ok := AddonKindIn(serverType, dir)
	if !ok {
		return nil, errors.New(idioma.T("este tipo de servidor no usa plugins ni mods"))
	}
	loaders, _ := json.Marshal(kind.loaders)
	games, _ := json.Marshal([]string{version})
	filter := url.Values{"loaders": {string(loaders)}, "game_versions": {string(games)}, "include_changelog": {"false"}}.Encode()

	var out []AddonFile
	seen := map[string]bool{}
	var add func(id string, needed bool) error
	add = func(id string, needed bool) error {
		if seen[id] || needed && installed[id] {
			return nil
		}
		seen[id] = true
		if len(seen) > 40 {
			return errors.New(idioma.T("necesita demasiados complementos"))
		}
		base := modrinthURL + "/project/" + url.PathEscape(id)
		var p struct {
			Title      string
			ClientSide string `json:"client_side"`
		}
		if err := download.JSON(ctx, base, &p); err != nil {
			return err
		}
		var all []modrinthVersion
		if err := download.JSON(ctx, base+"/version?"+filter, &all); err != nil {
			return err
		}
		v, ok := newestAddon(all)
		if ok && (id == GeyserMod || id == FloodgateMod) {
			v = all[0] // cada compilacion es para el Bedrock del momento
		}
		if !ok {
			return fmt.Errorf(idioma.T("%s: %w con la %s en este tipo de servidor"), p.Title, ErrNoAddon, version)
		}
		for _, d := range v.Dependencies {
			if d.Type != "required" && d.Type != "incompatible" {
				continue
			}
			if d.Project == "" && d.Version != "" {
				var x struct {
					Project string `json:"project_id"`
				}
				if err := download.JSON(ctx, modrinthURL+"/version/"+url.PathEscape(d.Version), &x); err != nil {
					return err
				}
				d.Project = x.Project
			}
			if d.Project == "" {
				continue
			}
			if d.Type == "incompatible" {
				if installed[d.Project] && d.Project != id {
					return fmt.Errorf(idioma.T("%s no es compatible con otro %s que ya tienes instalado"), p.Title, kind.Name)
				}
				continue
			}
			if err := add(d.Project, true); err != nil {
				return fmt.Errorf(idioma.T("%s necesita otro %s: %w"), p.Title, kind.Name, err)
			}
		}
		f, err := v.file()
		if err != nil {
			return fmt.Errorf("%s: %w", p.Title, err)
		}
		f.ID, f.Title, f.Label, f.Needed = id, p.Title, p.Title, needed
		f.ForEveryone, f.ServerOnly = p.ClientSide == "required", p.ClientSide == "unsupported"
		out = append(out, f)
		return nil
	}
	if err := add(id, false); err != nil {
		return nil, err
	}
	return out, nil
}

// newestAddon prefiere las terminadas; all va de la mas reciente a la mas antigua.
func newestAddon(all []modrinthVersion) (modrinthVersion, bool) {
	for _, kind := range []string{"release", "beta", "alpha"} {
		for _, v := range all {
			if v.Type == kind && len(v.Files) > 0 {
				return v, true
			}
		}
	}
	return modrinthVersion{}, false
}

func (v modrinthVersion) file() (AddonFile, error) {
	f := v.Files[0]
	for _, x := range v.Files {
		if x.Primary {
			f = x
			break
		}
	}
	u, err := url.Parse(f.URL)
	if err != nil || u.Scheme != "https" || u.Host != modrinthFiles {
		return AddonFile{}, errors.New(idioma.T("la descarga no viene de Modrinth"))
	}
	if !SafeJar(f.Filename) {
		return AddonFile{}, errors.New(idioma.T("no es un archivo .jar"))
	}
	return AddonFile{File: download.File{URL: f.URL, HashAlgo: "sha512", Hash: f.Hashes.SHA512}, Version: v.Number, Name: f.Filename}, nil
}

// SafeJar indica si el nombre sirve tal cual dentro de la carpeta en cualquier sistema.
func SafeJar(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".jar") && len(name) < 200 && !strings.HasPrefix(name, ".") &&
		path.Base(name) == name && !strings.ContainsAny(name, "\\/:*?\"<>|") &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < 32 || r == 127 })
}
