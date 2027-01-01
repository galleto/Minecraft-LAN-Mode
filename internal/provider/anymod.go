package provider

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Quien quiere un mod suele saberse el nombre y nada mas. Aqui se busca sin preguntar el
// tipo de servidor ni la version, y despues se elige lo que sirva para todo lo marcado.

var modLoaders = []string{"fabric", "neoforge", "forge", "quilt"} // si da igual, el primero

// FindAny busca mods de cualquier tipo y, si hay texto, tambien modpacks.
func FindAny(ctx context.Context, q Query) ([]Addon, error) {
	type answer struct {
		list []Addon
		err  error
	}
	packs := make(chan answer, 1)
	go func() {
		if q.Text == "" {
			packs <- answer{}
			return
		}
		list, err := FindPacks(ctx, Query{Text: q.Text})
		for i := range list {
			list[i].Pack = true
		}
		packs <- answer{list, err}
	}()
	var any []string
	for _, l := range modLoaders {
		any = append(any, "categories:"+l)
	}
	facets := [][]string{{"project_type:mod"}, any, {"server_side:required", "server_side:optional", "server_side:unknown"}}
	if q.Text == "" {
		facets = append(facets, []string{"categories!=library"})
	}
	list, err := search(ctx, facets, q)
	other := <-packs
	if err != nil && (other.err != nil || q.Text == "") {
		return nil, err
	}
	list = append(list, other.list...)
	if q.Text != "" {
		sortFound(list, q.Text)
	}
	return list, nil
}

// sortFound pone primero lo que mas se parece a lo escrito y, si empatan, lo mas usado.
func sortFound(list []Addon, text string) {
	slices.SortStableFunc(list, func(a, b Addon) int {
		return cmp.Or(match(b.Title, text)-match(a.Title, text), cmp.Compare(b.Downloads, a.Downloads))
	})
}

// Fit es un servidor en el que funciona todo lo elegido.
type Fit struct{ ServerType, Game string }

// ErrNoFit: cada uno funciona, pero no hay una version con todos.
var ErrNoFit = idioma.Error("no hay una versión de Minecraft en la que funcionen todos juntos. Quita uno de los que ya elegiste")

// FitMods elige el tipo de servidor y la version mas reciente en los que estan todos los
// mods, tambien con lo que cada uno necesita.
func FitMods(ctx context.Context, ids []string) (Fit, error) {
	type one struct {
		stable, all map[Fit]bool
		err         error
	}
	got := make([]one, len(ids))
	done := make(chan struct{})
	for i, id := range ids {
		go func() {
			got[i].stable, got[i].all, got[i].err = modFits(ctx, id)
			done <- struct{}{}
		}()
	}
	for range ids {
		<-done
	}
	for _, g := range got {
		if g.err != nil {
			return Fit{}, g.err
		}
	}
	offers := map[string][]Version{}
	for _, t := range modLoaders {
		p, err := Get(t)
		if err != nil {
			return Fit{}, err
		}
		if offers[t], err = p.Versions(ctx, false); err != nil {
			return Fit{}, err
		}
	}
	var stable, rest []Fit
	for f := range got[0].all {
		v, ok := Find(offers[f.ServerType], f.Game)
		if !ok {
			continue
		}
		in, good := true, !v.Beta
		for _, g := range got {
			in, good = in && g.all[f], good && g.stable[f]
		}
		if good && in {
			stable = append(stable, f)
		} else if in {
			rest = append(rest, f)
		}
	}
	order := func(a, b Fit) int {
		if a.Game != b.Game {
			if newerBuild(a.Game, b.Game) {
				return -1
			}
			return 1
		}
		return slices.Index(modLoaders, a.ServerType) - slices.Index(modLoaders, b.ServerType)
	}
	slices.SortFunc(stable, order)
	slices.SortFunc(rest, order)
	// A veces el mod esta, pero lo que necesita aun no: se prueba la siguiente.
	for _, f := range firstFits(append(stable, rest...), 6) {
		err := fitWorks(ctx, f, ids)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, ErrNoAddon) {
			return Fit{}, err
		}
	}
	if len(ids) == 1 {
		return Fit{}, errors.New(idioma.T("ese mod no tiene una versión que esta app pueda instalar"))
	}
	return Fit{}, ErrNoFit
}

func firstFits(all []Fit, n int) []Fit { return all[:min(n, len(all))] }

func fitWorks(ctx context.Context, f Fit, ids []string) error {
	for _, id := range ids {
		if _, err := ResolveAddon(ctx, f.ServerType, f.Game, "mods", id, map[string]bool{}); err != nil {
			return err
		}
	}
	return nil
}

// modFits lee para que tipos y versiones publico archivos un mod.
func modFits(ctx context.Context, id string) (stable, all map[Fit]bool, err error) {
	loaders, err := json.Marshal(modLoaders)
	if err != nil {
		return nil, nil, err
	}
	var list []struct {
		Type    string `json:"version_type"`
		Loaders []string
		Games   []string `json:"game_versions"`
	}
	u := modrinthURL + "/project/" + url.PathEscape(id) + "/version?" + url.Values{"loaders": {string(loaders)}, "include_changelog": {"false"}}.Encode()
	if err := download.JSON(ctx, u, &list); err != nil {
		return nil, nil, fmt.Errorf(idioma.T("no se pudo revisar ese mod: %w"), err)
	}
	stable, all = map[Fit]bool{}, map[Fit]bool{}
	for _, v := range list {
		for _, l := range v.Loaders {
			if !slices.Contains(modLoaders, strings.ToLower(l)) {
				continue
			}
			for _, g := range v.Games {
				f := Fit{strings.ToLower(l), g}
				all[f] = true
				if v.Type == "release" {
					stable[f] = true
				}
			}
		}
	}
	return stable, all, nil
}
