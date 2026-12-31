package provider

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"runtime"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// BedrockID es el servidor oficial de Bedrock, de Mojang. No sale en All: sus mundos no
// sirven en los de Java, asi que no se puede pasar de uno a otro.
const BedrockID = "bedrock"

type bedrock struct{}

func (bedrock) ID() string    { return BedrockID }
func (bedrock) Name() string  { return "Bedrock" }
func (bedrock) About() string { return idioma.T("El servidor oficial de Bedrock") }

// Mojang publica aqui las descargas que enseña su pagina.
var linksURL = "https://net-secondary.web.minecraft-services.net/api/v1.0/download/links"

var bedrockZipRE = regexp.MustCompile(`/bedrock-server-(\d+(?:\.\d+)+)\.zip$`)

// BedrockSystem explica por que este equipo no puede usar el servidor oficial; vacio si puede.
func BedrockSystem() string { return bedrockSystem(runtime.GOOS, runtime.GOARCH) }

func bedrockSystem(system, arch string) string {
	switch {
	case system == "darwin":
		return idioma.T("Mojang no hace servidor de Bedrock para Mac")
	case system != "windows" && system != "linux", system == "linux" && arch != "amd64":
		return idioma.T("Mojang no hace servidor de Bedrock para este equipo")
	}
	return ""
}

func bedrockLink(ctx context.Context) (link, version string, err error) {
	kind := "serverBedrockLinux"
	if runtime.GOOS == "windows" {
		kind = "serverBedrockWindows"
	}
	var r struct {
		Result struct {
			Links []struct{ DownloadType, DownloadURL string }
		}
	}
	if err := download.JSON(ctx, linksURL, &r); err != nil {
		return "", "", err
	}
	for _, l := range r.Result.Links {
		m := bedrockZipRE.FindStringSubmatch(l.DownloadURL)
		if l.DownloadType != kind || m == nil {
			continue
		}
		u, err := url.Parse(l.DownloadURL)
		if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".minecraft.net") {
			continue
		}
		return l.DownloadURL, m[1], nil
	}
	return "", "", errors.New(idioma.T("Mojang no publica ahora mismo el servidor de Bedrock; inténtalo más tarde"))
}

// Versions solo ofrece la ultima: los celulares se actualizan solos y no entran a otra.
func (bedrock) Versions(ctx context.Context, _ bool) ([]Version, error) {
	_, v, err := bedrockLink(ctx)
	if err != nil {
		return nil, err
	}
	return []Version{{ID: v}}, nil
}

func (bedrock) Resolve(ctx context.Context, version string) (Build, error) {
	link, v, err := bedrockLink(ctx)
	if err != nil {
		return Build{}, err
	}
	if v != version {
		return Build{}, errors.New(idioma.T("Mojang ya no publica el servidor de Bedrock ") + version)
	}
	return Build{Jar: download.File{URL: link, Label: "Bedrock " + v}}, nil
}
