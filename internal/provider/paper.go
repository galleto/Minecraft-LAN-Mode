package provider

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// paper usa la API Fill v3 de PaperMC, que exige un User-Agent propio.
type paper struct{}

func (paper) ID() string   { return "paper" }
func (paper) Name() string { return "Paper" }
func (paper) About() string {
	return idioma.T("Rápido y muy probado. También usa los plugins de Spigot y Bukkit")
}

var paperURL = "https://fill.papermc.io/v3/projects/paper"

type paperBuild struct {
	ID        int
	Channel   string // ALPHA, BETA, STABLE o RECOMMENDED
	Downloads map[string]struct {
		URL       string
		Checksums struct{ SHA256 string }
	}
}

func (b paperBuild) stable() bool { return b.Channel == "STABLE" || b.Channel == "RECOMMENDED" }

func latestPaper(ctx context.Context, version string) (b paperBuild, err error) {
	err = download.JSON(ctx, paperURL+"/versions/"+version+"/builds/latest", &b)
	return b, err
}

// Las antiguas que PaperMC corrigio al salir Log4Shell, en diciembre de 2021.
var patchedPaper = []string{"1.17.1", "1.16.5", "1.15.2", "1.14.4", "1.13.2", "1.12.2", "1.11.2", "1.10.2", "1.9.4", "1.8.8"}

var paperCache struct {
	sync.Mutex
	at       time.Time
	versions []Version
}

func (paper) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	c := &paperCache
	c.Lock()
	defer c.Unlock()
	if c.versions == nil || time.Since(c.at) > 30*time.Minute {
		var p struct{ Versions map[string][]string }
		if err := download.JSON(ctx, paperURL, &p); err != nil {
			return nil, err
		}
		has := map[string]bool{}
		for _, family := range p.Versions {
			for _, id := range family {
				has[id] = !IsOld(id) || slices.Contains(patchedPaper, id)
			}
		}
		all, err := offered(ctx, true, func(id string) bool { return has[id] })
		if err != nil {
			return nil, err
		}
		// Paper tarda semanas en dar por buena una version nueva: se pregunta desde la
		// mas reciente hasta dar con una estable.
		for i := range all {
			if all[i].Snapshot {
				continue
			}
			b, err := latestPaper(ctx, all[i].ID)
			if err != nil {
				return nil, err
			}
			if b.stable() {
				break
			}
			all[i].Beta = true
		}
		c.versions, c.at = all, time.Now()
	}
	var out []Version
	for _, v := range c.versions {
		if snapshots || !v.Snapshot {
			out = append(out, v)
		}
	}
	return out, nil
}

func (paper) Resolve(ctx context.Context, version string) (Build, error) {
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	b, err := latestPaper(ctx, version)
	if err != nil {
		return Build{}, fmt.Errorf(idioma.T("no hay Paper para la versión %s: %w"), version, err)
	}
	jar, ok := b.Downloads["server:default"]
	if !ok || jar.URL == "" {
		return Build{}, fmt.Errorf(idioma.T("PaperMC no publica servidor para la versión %s"), version)
	}
	build := Build{
		Jar: download.File{URL: jar.URL, Label: fmt.Sprintf(idioma.T("Paper %s (compilación %d)"), version, b.ID),
			HashAlgo: "sha256", Hash: jar.Checksums.SHA256},
		JavaMajor: d.JavaVersion.MajorVersion,
	}
	if d.Downloads.Server != nil {
		// Paper parte del servidor oficial y lo busca aqui antes de bajarlo.
		build.Extra = []Extra{{d.server(version), "cache/mojang_" + version + ".jar"}}
	}
	return build, nil
}
