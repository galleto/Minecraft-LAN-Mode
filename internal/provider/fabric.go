package provider

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

type fabric struct{}

func (fabric) ID() string   { return "fabric" }
func (fabric) Name() string { return "Fabric" }
func (fabric) About() string {
	return idioma.T("El más ligero. Lo usan muchos mods modernos y se actualiza rápido")
}

var fabricURL = "https://meta.fabricmc.net/v2/versions"

func (fabric) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	var games []struct{ Version string }
	if err := download.JSON(ctx, fabricURL+"/game", &games); err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, g := range games {
		has[g.Version] = true
	}
	return offered(ctx, snapshots, func(id string) bool { return has[id] && !IsOld(id) })
}

func (fabric) Resolve(ctx context.Context, version string) (Build, error) {
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	if d.Downloads.Server == nil {
		return Build{}, fmt.Errorf(idioma.T("Mojang no publica servidor para la versión %s"), version)
	}
	var loaders []struct {
		Loader struct {
			Version string
			Stable  bool
		}
	}
	if err := download.JSON(ctx, fabricURL+"/loader/"+version, &loaders); err != nil {
		return Build{}, err
	}
	if len(loaders) == 0 {
		return Build{}, fmt.Errorf(idioma.T("no hay Fabric para la versión %s"), version)
	}
	loader := loaders[0].Loader.Version
	for _, l := range loaders {
		if l.Loader.Stable {
			loader = l.Loader.Version
			break
		}
	}
	var installers []struct {
		URL, Version string
		Stable       bool
	}
	if err := download.JSON(ctx, fabricURL+"/installer", &installers); err != nil {
		return Build{}, err
	}
	for _, i := range installers {
		if !i.Stable {
			continue
		}
		// El .jar que arma meta.fabricmc.net no trae hash. Es este mismo mas un archivo
		// de texto, asi que se baja el original, que si lo trae, y se le añade.
		url := strings.TrimSuffix(i.URL, ".jar") + "-server.jar"
		sum, err := download.Text(ctx, url+".sha256")
		if err != nil {
			return Build{}, err
		}
		return Build{
			Jar: download.File{URL: url, Label: "Fabric " + loader, HashAlgo: "sha256", Hash: strings.TrimSpace(sum)},
			Finish: func(jar string) error {
				return addToZip(jar, "install.properties", "fabric-loader-version="+loader+"\ngame-version="+version+"\n")
			},
			Extra:     []Extra{{d.server(version), ".fabric/server/" + version + "-server.jar"}},
			JavaMajor: d.JavaVersion.MajorVersion,
		}, nil
	}
	return Build{}, errors.New(idioma.T("Fabric no ofrece ahora ningún instalador estable"))
}

// addToZip añade un archivo de texto a un .jar.
func addToZip(path, name, text string) error {
	in, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	defer f.Close()
	z := zip.NewWriter(f)
	for _, e := range in.File {
		// Las carpetas de estos .jar traen datos comprimidos vacios, que Go rechaza, y
		// Java no las necesita.
		if e.Name == name || e.FileInfo().IsDir() {
			continue
		}
		if err := z.Copy(e); err != nil {
			return err
		}
	}
	w, err := z.Create(name)
	if err == nil {
		_, err = w.Write([]byte(text))
	}
	if err == nil {
		err = z.Close()
	}
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		return err
	}
	in.Close() // Windows no deja sustituir un archivo abierto
	return os.Rename(tmp, path)
}
