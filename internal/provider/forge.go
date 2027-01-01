package provider

import (
	"context"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Forge y NeoForge publican un instalador que arma el servidor en la carpeta.

type forge struct{}

func (forge) ID() string   { return "forge" }
func (forge) Name() string { return "Forge" }
func (forge) About() string {
	return idioma.T("El clásico: el de los mods de la 1.12.2, 1.16.5 o 1.20.1")
}

var (
	forgeURL    = "https://files.minecraftforge.net/net/minecraftforge/forge/promotions_slim.json"
	forgeMaven  = "https://maven.minecraftforge.net/net/minecraftforge/forge/"
	neoforgeURL = "https://maven.neoforged.net/api/maven/versions/releases/net/neoforged/neoforge"
	neoMaven    = "https://maven.neoforged.net/releases/net/neoforged/neoforge/"
)

// Las antiguas que Forge corrigio al salir Log4Shell.
var patchedForge = []string{"1.17.1", "1.16.5", "1.15.2", "1.14.4", "1.13.2", "1.12.2"}

func forgeBuilds(ctx context.Context) (map[string]string, error) {
	var p struct{ Promos map[string]string }
	err := download.JSON(ctx, forgeURL, &p)
	return p.Promos, err
}

func (forge) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	promos, err := forgeBuilds(ctx)
	if err != nil {
		return nil, err
	}
	all, err := offered(ctx, snapshots, func(id string) bool {
		return promos[id+"-latest"] != "" && (!IsOld(id) || slices.Contains(patchedForge, id))
	})
	for i := range all {
		all[i].Beta = promos[all[i].ID+"-recommended"] == ""
	}
	return all, err
}

func (forge) Resolve(ctx context.Context, version string) (Build, error) {
	promos, err := forgeBuilds(ctx)
	if err != nil {
		return Build{}, err
	}
	build := promos[version+"-recommended"]
	if build == "" {
		build = promos[version+"-latest"]
	}
	if build == "" {
		return Build{}, fmt.Errorf(idioma.T("no hay Forge para la versión %s"), version)
	}
	return forgeInstaller(ctx, version, build)
}

func forgeInstaller(ctx context.Context, version, build string) (Build, error) {
	full := version + "-" + build
	return installer(ctx, version, "Forge "+full, forgeMaven+full+"/forge-"+full+"-installer.jar")
}

func installer(ctx context.Context, version, label, url string) (Build, error) {
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	sum, err := download.Text(ctx, url+".sha256")
	if err != nil {
		return Build{}, err
	}
	sum = strings.TrimSpace(sum)
	if b, err := hex.DecodeString(sum); err != nil || len(b) != 32 {
		return Build{}, fmt.Errorf(idioma.T("no se pudo verificar %s"), label)
	}
	return Build{Jar: download.File{URL: url, Label: label, HashAlgo: "sha256", Hash: sum},
		JavaMajor: d.JavaVersion.MajorVersion, Install: []string{"--installServer"}}, nil
}

type neoforge struct{}

func (neoforge) ID() string   { return "neoforge" }
func (neoforge) Name() string { return "NeoForge" }
func (neoforge) About() string {
	return idioma.T("El sucesor de Forge, para mods grandes de la 1.20.2 en adelante")
}

// neoBuilds da la mejor compilacion por version del juego. Las suyas empiezan por la del
// juego sin el "1.": 21.1.200 es para la 1.21.1, 21.0.5 para la 1.21 y 26.4.1.7 para la 26.4.1.
func neoBuilds(ctx context.Context) (map[string]string, error) {
	var r struct{ Versions []string }
	if err := download.JSON(ctx, neoforgeURL, &r); err != nil {
		return nil, err
	}
	return pickNeo(r.Versions), nil
}

func pickNeo(all []string) map[string]string {
	out := map[string]string{}
	for _, v := range all { // de la mas antigua a la mas reciente
		if strings.Contains(v, "+") || strings.Contains(v, "craftmine") {
			continue // para snapshots
		}
		base, beta := strings.CutSuffix(v, "-beta")
		if strings.Contains(base, "-") {
			continue
		}
		n := strings.Split(base, ".")
		game := ""
		switch {
		case len(n) == 3:
			game = "1." + n[0] + "." + n[1]
		case len(n) == 4:
			game = n[0] + "." + n[1] + "." + n[2]
		default:
			continue
		}
		game = strings.TrimSuffix(game, ".0")
		if old := out[game]; beta && old != "" && !strings.HasSuffix(old, "-beta") {
			continue
		}
		out[game] = v
	}
	return out
}

func (neoforge) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	builds, err := neoBuilds(ctx)
	if err != nil {
		return nil, err
	}
	all, err := offered(ctx, false, func(id string) bool { return builds[id] != "" })
	for i := range all {
		all[i].Beta = strings.HasSuffix(builds[all[i].ID], "-beta")
	}
	return all, err
}

func (neoforge) Resolve(ctx context.Context, version string) (Build, error) {
	builds, err := neoBuilds(ctx)
	if err != nil {
		return Build{}, err
	}
	v := builds[version]
	if v == "" {
		return Build{}, fmt.Errorf(idioma.T("no hay NeoForge para la versión %s"), version)
	}
	return installer(ctx, version, "NeoForge "+v, neoMaven+v+"/neoforge-"+v+"-installer.jar")
}
