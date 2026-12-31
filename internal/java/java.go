// Package java consigue el Java que pide cada version, sin instalar nada en el sistema.
package java

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

const adoptiumURL = "https://api.adoptium.net/v3/assets/latest"

var mu sync.Mutex // dos servidores no deben descargar el mismo Java a la vez

// Ensure devuelve un Java de esa version: el que ya bajo la app, el del sistema
// si coincide exactamente, o uno nuevo de Eclipse Temurin guardado en dir.
func Ensure(ctx context.Context, dir string, major int, p download.Progress) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	home := filepath.Join(dir, strconv.Itoa(major))
	if j := find(home); j != "" {
		return j, nil
	}
	if j, err := exec.LookPath("java"); err == nil && majorOf(ctx, j) == major {
		return j, nil
	}

	goos := map[string]string{"linux": "linux", "windows": "windows", "darwin": "mac"}[runtime.GOOS]
	arch := map[string]string{"amd64": "x64", "arm64": "aarch64"}[runtime.GOARCH]
	if goos == "" || arch == "" {
		return "", fmt.Errorf(idioma.T("no hay Java automático para %s/%s"), runtime.GOOS, runtime.GOARCH)
	}
	var assets []struct {
		Binary struct {
			Package struct{ Name, Link, Checksum string }
		}
	}
	url := fmt.Sprintf("%s/%d/hotspot?os=%s&architecture=%s&image_type=jre", adoptiumURL, major, goos, arch)
	if err := download.JSON(ctx, url, &assets); err != nil {
		return "", fmt.Errorf(idioma.T("buscando Java %d: %w"), major, err)
	}
	if len(assets) == 0 && goos == "mac" && arch == "aarch64" {
		// Java 8 no existe para los Mac con Apple Silicon: sirve el de Intel, con Rosetta.
		if err := download.JSON(ctx, strings.Replace(url, "=aarch64", "=x64", 1), &assets); err != nil {
			return "", fmt.Errorf(idioma.T("buscando Java %d: %w"), major, err)
		}
	}
	if len(assets) == 0 {
		return "", fmt.Errorf(idioma.T("Adoptium no ofrece Java %d para este equipo"), major)
	}
	pkg := assets[0].Binary.Package
	archive := filepath.Join(dir, filepath.Base(pkg.Name))
	label := fmt.Sprintf("Java %d", major)
	if err := download.Fetch(ctx, download.File{URL: pkg.Link, Label: label, HashAlgo: "sha256", Hash: pkg.Checksum}, archive, p); err != nil {
		return "", err
	}
	defer os.Remove(archive)

	tmp, err := os.MkdirTemp(dir, "instalando-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err := extract(archive, tmp); err != nil {
		return "", fmt.Errorf(idioma.T("descomprimiendo %s: %w"), label, err)
	}
	j := find(tmp)
	if j == "" || majorOf(ctx, j) != major {
		return "", fmt.Errorf(idioma.T("el %s descargado no funciona en este equipo"), label)
	}
	// home solo puede ser una instalacion incompleta: find no encontro nada en ella.
	if err := os.RemoveAll(home); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, home); err != nil {
		return "", err
	}
	return find(home), nil
}

func find(dir string) string {
	name := "java"
	if runtime.GOOS == "windows" {
		name = "java.exe"
	}
	found := ""
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && d.Name() == name && filepath.Base(filepath.Dir(p)) == "bin" {
			found = p
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

var versionRE = regexp.MustCompile(`version "(?:1\.)?(\d+)`)

func majorOf(ctx context.Context, java string) int {
	cmd := exec.CommandContext(ctx, java, "-version")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0
	}
	return parseMajor(string(out))
}

func parseMajor(out string) int {
	m := versionRE.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(m[1]))
	return n
}
