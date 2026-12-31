package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

const (
	manifestURL   = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	oldestVersion = "1.7.10"
	// Las anteriores a esta tienen el fallo critico Log4Shell. Solo se ofrecen si hay un
	// arreglo oficial: en Vanilla, los de Mojang de LogFix.
	safeVersion = "1.18.1"
)

type manifestVersion struct{ ID, Type, URL string }

var manifestCache struct {
	sync.Mutex
	at       time.Time
	versions []manifestVersion
}

// manifest devuelve las versiones de Mojang de la mas nueva a la mas antigua.
func manifest(ctx context.Context) ([]manifestVersion, error) {
	c := &manifestCache
	c.Lock()
	defer c.Unlock()
	if c.versions != nil && time.Since(c.at) < 30*time.Minute {
		return c.versions, nil
	}
	var m struct{ Versions []manifestVersion }
	if err := download.JSON(ctx, manifestURL, &m); err != nil {
		return nil, err
	}
	c.versions, c.at = supported(m.Versions), time.Now()
	return c.versions, nil
}

func supported(all []manifestVersion) []manifestVersion {
	out, old := []manifestVersion{}, false
	for _, v := range all {
		if !old || v.Type == "release" { // sin snapshots antiguas: no hay arreglo para cada una
			out = append(out, v)
		}
		old = old || v.ID == safeVersion
		if v.ID == oldestVersion {
			break
		}
	}
	return out
}

// IsOld indica una version anterior a la que corrigio Log4Shell.
func IsOld(version string) bool {
	var n [3]int
	base, _, _ := strings.Cut(version, "-")
	for i, p := range strings.SplitN(base, ".", 3) {
		n[i], _ = strconv.Atoi(p)
	}
	return n[0] == 1 && (n[1] < 18 || n[1] == 18 && n[2] < 1)
}

// LogFix es el arreglo que Mojang publico para los servidores antiguos: un archivo que
// va en la carpeta. La 1.17 no lo necesita, le basta con una opcion de Java.
func LogFix(version string) (Extra, bool) {
	if !IsOld(version) || strings.HasPrefix(version, "1.17") {
		return Extra{}, false
	}
	name, hash := "log4j2_112-116.xml", "02937d122c86ce73319ef9975b58896fc1b491d1"
	if n, _ := strconv.Atoi(strings.Split(version, ".")[1]); n < 12 {
		name, hash = "log4j2_17-111.xml", "4bb89a97a66f350bc9f73b3ca8509632682aea2e"
	}
	return Extra{download.File{URL: "https://launcher.mojang.com/v1/objects/" + hash + "/" + name, Label: idioma.T("el arreglo de seguridad de Mojang"),
		HashAlgo: "sha1", Hash: hash}, name}, true
}

type versionDetail struct {
	JavaVersion struct{ MajorVersion int }
	Downloads   struct {
		Server *struct{ SHA1, URL string }
	}
}

func mojangDetail(ctx context.Context, id string) (*versionDetail, error) {
	all, err := manifest(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range all {
		if v.ID != id {
			continue
		}
		var d versionDetail
		if err := download.JSON(ctx, v.URL, &d); err != nil {
			return nil, err
		}
		if d.JavaVersion.MajorVersion == 0 {
			return nil, fmt.Errorf(idioma.T("Mojang no indica qué Java necesita la versión %s"), id)
		}
		if d.JavaVersion.MajorVersion == 16 {
			d.JavaVersion.MajorVersion = 17 // la 16 ya no se publica y la 1.17 funciona con esta
		}
		return &d, nil
	}
	return nil, fmt.Errorf(idioma.T("la versión %q no está disponible"), id)
}

type vanilla struct{}

func (vanilla) ID() string   { return "vanilla" }
func (vanilla) Name() string { return "Vanilla" }
func (vanilla) About() string {
	return idioma.T("El Minecraft de siempre, tal como lo hace Mojang")
}

func (vanilla) Versions(ctx context.Context, snapshots bool) ([]Version, error) {
	return offered(ctx, snapshots, func(string) bool { return true })
}

// offered son las versiones de Mojang, de nueva a antigua, que acepta has.
func offered(ctx context.Context, snapshots bool, has func(id string) bool) ([]Version, error) {
	all, err := manifest(ctx)
	if err != nil {
		return nil, err
	}
	var out []Version
	for _, v := range all {
		if !has(v.ID) {
			continue
		}
		if v.Type == "release" || snapshots && v.Type == "snapshot" {
			out = append(out, Version{ID: v.ID, Snapshot: v.Type == "snapshot"})
		}
	}
	return out, nil
}

func (vanilla) Resolve(ctx context.Context, version string) (Build, error) {
	d, err := mojangDetail(ctx, version)
	if err != nil {
		return Build{}, err
	}
	if d.Downloads.Server == nil {
		return Build{}, fmt.Errorf(idioma.T("Mojang no publica servidor para la versión %s"), version)
	}
	b := Build{Jar: d.server(version), JavaMajor: d.JavaVersion.MajorVersion}
	if fix, ok := LogFix(version); ok {
		b.Extra = []Extra{fix}
	}
	return b, nil
}

func (d *versionDetail) server(version string) download.File {
	return download.File{
		URL: d.Downloads.Server.URL, Label: "Minecraft " + version,
		HashAlgo: "sha1", Hash: d.Downloads.Server.SHA1,
	}
}
