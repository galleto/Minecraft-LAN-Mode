package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// arclight junta NeoForge con los plugins de Bukkit.
type arclight struct{}

func (arclight) ID() string    { return "arclight" }
func (arclight) Name() string  { return "Arclight" }
func (arclight) About() string { return idioma.T("Mods de NeoForge y plugins a la vez") }

var arclightURL = "https://api.github.com/repos/IzzelAliz/Arclight/releases?per_page=30"

type arclightJar struct {
	url, hash string
	beta      bool
}

var arclightCache struct {
	sync.Mutex
	at   time.Time
	jars map[string]arclightJar
}

var arclightRE = regexp.MustCompile(`^arclight-neoforge-(\d+(?:\.\d+)+)-.+\.jar$`)

// arclightJars da el archivo mas reciente por version. Solo cuentan los que traen hash.
func arclightJars(ctx context.Context) (map[string]arclightJar, error) {
	c := &arclightCache
	c.Lock()
	defer c.Unlock()
	if c.jars != nil && time.Since(c.at) < 30*time.Minute {
		return c.jars, nil
	}
	var releases []struct {
		Prerelease bool
		Assets     []struct {
			Name, Digest string
			URL          string `json:"browser_download_url"`
		}
	}
	if err := download.JSON(ctx, arclightURL, &releases); err != nil {
		return nil, err
	}
	jars := map[string]arclightJar{}
	for _, r := range releases {
		for _, a := range r.Assets {
			m := arclightRE.FindStringSubmatch(a.Name)
			hash, ok := strings.CutPrefix(a.Digest, "sha256:")
			if m == nil || !ok || !strings.HasPrefix(a.URL, "https://github.com/IzzelAliz/Arclight/") {
				continue
			}
			if old, seen := jars[m[1]]; !seen || old.beta && !r.Prerelease {
				jars[m[1]] = arclightJar{a.URL, hash, r.Prerelease}
			}
		}
	}
	c.jars, c.at = jars, time.Now()
	return jars, nil
}

func (arclight) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	jars, err := arclightJars(ctx)
	if err != nil {
		return nil, err
	}
	all, err := offered(ctx, false, func(id string) bool { return jars[id].url != "" })
	for i := range all {
		all[i].Beta = jars[all[i].ID].beta
	}
	return all, err
}

func (arclight) Resolve(ctx context.Context, version string) (Build, error) {
	jars, err := arclightJars(ctx)
	if err != nil {
		return Build{}, err
	}
	j, ok := jars[version]
	if !ok {
		return Build{}, fmt.Errorf(idioma.T("no hay Arclight para la versión %s"), version)
	}
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	return Build{Jar: download.File{URL: j.url, Label: "Arclight " + version, HashAlgo: "sha256", Hash: j.hash}, JavaMajor: d.JavaVersion.MajorVersion}, nil
}
