package provider

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/galleto/Minecraft-LAN-Mode/internal/download"
)

const (
	manifestURL = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	// Las versiones anteriores tienen el fallo critico Log4Shell; no se ofrecen.
	oldestVersion = "1.18.1"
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
	for i, v := range all {
		if v.ID == oldestVersion {
			return all[:i+1]
		}
	}
	return all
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
			return nil, fmt.Errorf("Mojang no indica qué Java necesita la versión %s", id)
		}
		return &d, nil
	}
	return nil, fmt.Errorf("la versión %q no está disponible", id)
}

type vanilla struct{}

func (vanilla) ID() string   { return "vanilla" }
func (vanilla) Name() string { return "Vanilla" }
func (vanilla) About() string {
	return "El Minecraft de siempre, sin mods ni plugins"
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
		return Build{}, fmt.Errorf("Mojang no publica servidor para la versión %s", version)
	}
	return Build{Jar: d.server(version), JavaMajor: d.JavaVersion.MajorVersion}, nil
}

func (d *versionDetail) server(version string) download.File {
	return download.File{
		URL: d.Downloads.Server.URL, Label: "Minecraft " + version,
		HashAlgo: "sha1", Hash: d.Downloads.Server.SHA1,
	}
}
