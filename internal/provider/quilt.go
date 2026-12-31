package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

type quilt struct{}

func (quilt) ID() string   { return "quilt" }
func (quilt) Name() string { return "Quilt" }
func (quilt) About() string {
	return idioma.T("Parecido a Fabric: usa sus mods y los propios de Quilt")
}

var quiltURL = "https://meta.quiltmc.org/v3/versions"

// QuiltGame es el servidor de Mojang, con un nombre que no choque con server.jar.
const QuiltGame = "quilt-minecraft.jar"

func (quilt) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	var games []struct{ Version string }
	if err := download.JSON(ctx, quiltURL+"/game", &games); err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, g := range games {
		has[g.Version] = !IsOld(g.Version)
	}
	return offered(ctx, snapshots, func(id string) bool { return has[id] })
}

func (quilt) Resolve(ctx context.Context, version string) (Build, error) {
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	if d.Downloads.Server == nil {
		return Build{}, fmt.Errorf(idioma.T("Mojang no publica servidor para la versión %s"), version)
	}
	var loaders []struct{ Version string }
	if err := download.JSON(ctx, quiltURL+"/loader", &loaders); err != nil {
		return Build{}, err
	}
	loader := ""
	for _, l := range loaders {
		if !strings.Contains(l.Version, "-") {
			loader = l.Version
			break
		}
	}
	var installers []struct {
		URL, Version string
		Hashes       struct{ SHA256 string }
	}
	if err := download.JSON(ctx, quiltURL+"/installer", &installers); err != nil {
		return Build{}, err
	}
	if loader == "" || len(installers) == 0 {
		return Build{}, errors.New(idioma.T("Quilt no publica ahora un instalador"))
	}
	i := installers[0]
	return Build{
		Jar:       download.File{URL: i.URL, Label: "Quilt " + loader, HashAlgo: "sha256", Hash: i.Hashes.SHA256},
		Extra:     []Extra{{d.server(version), QuiltGame}},
		JavaMajor: d.JavaVersion.MajorVersion,
		Install:   []string{"install", "server", version, loader, "--install-dir=."},
	}, nil
}
