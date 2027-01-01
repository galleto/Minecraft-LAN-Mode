package provider

import (
	"context"
	"errors"
	"net/url"
	"slices"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Pack es un modpack de Modrinth, con lo que necesita para funcionar.
type Pack struct {
	download.File
	Title, Version   string // version del modpack
	ServerType, Game string // tipo de servidor y version de Minecraft
	Loader           string // version de Forge, Fabric… que pide; puede faltar

	Curse   string   // "proyecto/archivo" de CurseForge
	Page    string   // su pagina, si no es de Modrinth
	Path    string   // archivo del usuario; vacio si es de Modrinth
	Missing []string // mods que su autor no pudo incluir
}

// SearchPacks busca modpacks que tienen servidor.
func SearchPacks(ctx context.Context, q Query) ([]Addon, error) {
	return search(ctx, [][]string{{"project_type:modpack"}, {"server_side:required", "server_side:optional"},
		{"categories:fabric", "categories:neoforge", "categories:forge", "categories:quilt"}}, q)
}

// ResolvePack elige la version mas reciente que esta app sabe instalar.
func ResolvePack(ctx context.Context, id string) (Pack, error) {
	base := modrinthURL + "/project/" + url.PathEscape(id)
	var p struct{ Title string }
	if err := download.JSON(ctx, base, &p); err != nil {
		return Pack{}, err
	}
	var all []struct {
		modrinthVersion
		Loaders []string
		Games   []string `json:"game_versions"`
	}
	if err := download.JSON(ctx, base+"/version?include_changelog=false", &all); err != nil {
		return Pack{}, err
	}
	can := map[string][]Version{}
	for _, stable := range []bool{true, false} {
		for _, v := range all {
			if stable != (v.Type == "release") || len(v.Files) == 0 {
				continue
			}
			for _, t := range []string{"neoforge", "fabric", "forge", "quilt"} {
				if !slices.Contains(v.Loaders, t) {
					continue
				}
				if can[t] == nil {
					prov, err := Get(t)
					if err != nil {
						return Pack{}, err
					}
					if can[t], err = prov.Versions(ctx, false); err != nil {
						return Pack{}, err
					}
				}
				for _, g := range slices.Backward(v.Games) {
					if _, ok := Find(can[t], g); !ok {
						continue
					}
					f, err := v.packFile()
					if err != nil {
						return Pack{}, err
					}
					f.Label = p.Title
					return PeekPack(ctx, Pack{File: f, Title: p.Title, Version: v.Number, ServerType: t, Game: g}), nil
				}
			}
		}
	}
	return Pack{}, errors.New(p.Title + idioma.T(" no tiene una versión que esta app pueda instalar"))
}

func (v modrinthVersion) packFile() (download.File, error) {
	f := v.Files[0]
	for _, x := range v.Files {
		if x.Primary {
			f = x
			break
		}
	}
	u, err := url.Parse(f.URL)
	if err != nil || u.Scheme != "https" || u.Host != modrinthFiles {
		return download.File{}, errors.New(idioma.T("la descarga no viene de Modrinth"))
	}
	return download.File{URL: f.URL, HashAlgo: "sha512", Hash: f.Hashes.SHA512}, nil
}
