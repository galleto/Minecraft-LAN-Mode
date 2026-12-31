package core

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// Un modpack de Modrinth es un .zip con una lista de mods y sus archivos de configuracion.

// packHosts son los sitios que Modrinth permite en un modpack.
var packHosts = []string{"cdn.modrinth.com", "github.com", "raw.githubusercontent.com", "gitlab.com"}

// packOwn son los archivos de la app o del usuario que un modpack no puede cambiar.
var packOwn = []string{"server.properties", "eula.txt", "ops.json", "whitelist.json", "banned-players.json", "banned-ips.json", "usercache.json",
	profileFile, launchFile, jarFile, provider.QuiltGame, "server-icon.png"}

const maxPack = 4 << 30

type packIndex struct {
	Game  string
	Files []struct {
		Path      string
		Hashes    struct{ SHA512 string }
		Env       *struct{ Server string }
		Downloads []string
	}
}

func (s *Server) installPack(ctx context.Context, id string) error {
	s.say(idioma.T("Buscando el modpack"))
	pack, err := provider.ResolvePack(ctx, id)
	if err != nil {
		return err
	}
	if v := s.Snapshot(); pack.ServerType != v.Provider || pack.Game != v.Version {
		return fmt.Errorf(idioma.T("ahora es para %s %s; crea otro servidor con él"), pack.ServerType, pack.Game)
	}
	tmp, err := os.MkdirTemp(s.dir, ".descargas-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := filepath.Join(tmp, "pack.mrpack")
	if err := download.Fetch(ctx, pack.File, archive, s.progress); err != nil {
		return err
	}
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	var index packIndex
	for _, f := range z.File {
		if f.Name == "modrinth.index.json" {
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = json.NewDecoder(r).Decode(&index)
			r.Close()
			if err != nil {
				return err
			}
		}
	}
	if index.Game != "minecraft" {
		return errors.New(idioma.T("el archivo no es un modpack de Minecraft"))
	}
	root, err := os.OpenRoot(s.dir) // nada puede salir de la carpeta del servidor
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range index.Files {
		if f.Env != nil && f.Env.Server == "unsupported" {
			continue
		}
		name, err := packPath(f.Path)
		if err != nil {
			return err
		}
		link := ""
		for _, d := range f.Downloads {
			if u, err := url.Parse(d); err == nil && u.Scheme == "https" && slices.Contains(packHosts, u.Host) {
				link = d
				break
			}
		}
		if link == "" {
			return fmt.Errorf(idioma.T("%s no viene de un sitio permitido"), name)
		}
		dst := filepath.Join(s.dir, name)
		if sameHash(dst, "sha512", f.Hashes.SHA512) {
			continue // de un intento anterior
		}
		part := filepath.Join(tmp, "archivo")
		if err := download.Fetch(ctx, download.File{URL: link, Label: filepath.Base(name), HashAlgo: "sha512", Hash: f.Hashes.SHA512}, part, s.progress); err != nil {
			return err
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		if err := os.Rename(part, dst); err != nil {
			return err
		}
	}
	s.say(idioma.T("Copiando la configuración del modpack"))
	total := uint64(0)
	for _, dir := range []string{"overrides/", "server-overrides/"} { // lo del servidor manda
		for _, f := range z.File {
			rel, ok := strings.CutPrefix(f.Name, dir)
			if !ok || rel == "" || strings.HasSuffix(rel, "/") || !f.Mode().IsRegular() {
				continue
			}
			if total += f.UncompressedSize64; total > maxPack {
				return errors.New(idioma.T("el modpack ocupa demasiado"))
			}
			name, err := packPath(rel)
			if err != nil {
				return err
			}
			if slices.Contains(packOwn, strings.ToLower(name)) {
				continue
			}
			if err := unzipTo(root, f, name); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}
	return nil
}

// packPath acepta solo rutas dentro del servidor.
func packPath(p string) (string, error) {
	name := filepath.FromSlash(p)
	if p == "" || strings.ContainsAny(p, "\\:") || !filepath.IsLocal(name) {
		return "", fmt.Errorf(idioma.T("el modpack trae una ruta no válida: %q"), p)
	}
	return filepath.Clean(name), nil
}
