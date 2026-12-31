package provider

import (
	"context"
	"fmt"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// purpur parte de Paper y añade mas opciones.
type purpur struct{}

func (purpur) ID() string    { return "purpur" }
func (purpur) Name() string  { return "Purpur" }
func (purpur) About() string { return idioma.T("Paper con muchas más opciones para cambiar el juego") }

var purpurURL = "https://api.purpurmc.org/v2/purpur"

func (purpur) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	var p struct{ Versions []string }
	if err := download.JSON(ctx, purpurURL, &p); err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, id := range p.Versions {
		has[id] = !IsOld(id)
	}
	return offered(ctx, snapshots, func(id string) bool { return has[id] })
}

func (purpur) Resolve(ctx context.Context, version string) (Build, error) {
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	var b struct{ Build, Result, MD5 string }
	if err := download.JSON(ctx, purpurURL+"/"+version+"/latest", &b); err != nil {
		return Build{}, fmt.Errorf(idioma.T("no hay Purpur para la versión %s: %w"), version, err)
	}
	if b.Result != "SUCCESS" {
		return Build{}, fmt.Errorf(idioma.T("la última compilación de Purpur para la %s falló; inténtalo más tarde"), version)
	}
	build := Build{Jar: download.File{URL: purpurURL + "/" + version + "/" + b.Build + "/download",
		Label: fmt.Sprintf(idioma.T("Purpur %s (compilación %s)"), version, b.Build), HashAlgo: "md5", Hash: b.MD5}, JavaMajor: d.JavaVersion.MajorVersion}
	if d.Downloads.Server != nil {
		build.Extra = []Extra{{d.server(version), "cache/mojang_" + version + ".jar"}}
	}
	return build, nil
}
