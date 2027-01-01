package core

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/config"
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

func (s *Server) installPack(ctx context.Context, w Wanted) error {
	tmp, err := os.MkdirTemp(s.dir, ".descargas-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive := w.File
	if w.Curse != "" {
		f, err := provider.CurseDownload(ctx, w.Curse, w.Title)
		if err != nil {
			return err
		}
		archive = filepath.Join(tmp, "pack.zip")
		if err := download.Fetch(ctx, f, archive, s.progress); err != nil {
			return err
		}
	}
	if archive == "" {
		s.say(idioma.T("Buscando el modpack"))
		pack, err := provider.ResolvePack(ctx, w.ID)
		if err != nil {
			return err
		}
		if v := s.Snapshot(); pack.ServerType != v.Provider || pack.Game != v.Version {
			return fmt.Errorf(idioma.T("ahora es para %s %s; crea otro servidor con él"), pack.ServerType, pack.Game)
		}
		archive = filepath.Join(tmp, "pack.mrpack")
		if err := download.Fetch(ctx, pack.File, archive, s.progress); err != nil {
			return err
		}
	}
	z, err := zip.OpenReader(archive)
	if os.IsNotExist(err) {
		return fmt.Errorf(idioma.T("ya no está el archivo %s. Ponlo otra vez ahí y pulsa Iniciar"), archive)
	}
	if err != nil {
		return err
	}
	defer z.Close()
	var index packIndex
	for _, f := range z.File {
		if f.Name == provider.PackIndex {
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
	if index.Game == "" && (w.File != "" || w.Curse != "") {
		return s.unpackServer(ctx, &z.Reader)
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
	fresh, total := !s.HasWorld(), uint64(0)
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
			if strings.EqualFold(name, "server.properties") {
				if err := s.packProperties(f, fresh); err != nil {
					return err
				}
				continue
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

// unpackServer copia un "Server Pack": los mods y su configuracion ya vienen dentro. Lo que
// sirve para arrancarlo fuera de la app no se copia: el programa lo baja la app de su sitio
// oficial y los scripts nunca se ejecutan.
func (s *Server) unpackServer(ctx context.Context, z *zip.Reader) error {
	base, jars := provider.PackRoot(z)
	if len(jars) == 0 {
		return errors.New(idioma.T("el archivo no es un modpack de Minecraft"))
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	level := "world"
	if dir, err := s.worldDir(); err == nil {
		level = filepath.Base(dir)
	}
	fresh := !s.HasWorld()
	files, total := map[*zip.File]string{}, int64(0)
	var props *zip.File
	for _, f := range z.File {
		rel, ok := strings.CutPrefix(f.Name, base)
		if !ok || rel == "" || strings.HasSuffix(rel, "/") || !f.Mode().IsRegular() {
			continue
		}
		if strings.EqualFold(rel, "server.properties") {
			props = f
			continue
		}
		name, err := packPath(rel)
		if err != nil {
			return err
		}
		if !packKeeps(rel) || !fresh && strings.HasPrefix(rel, level+"/") { // un mundo importado manda
			continue
		}
		files[f] = name
		if total += int64(f.UncompressedSize64); total > maxPack {
			return errors.New(idioma.T("el modpack ocupa demasiado"))
		}
	}
	done := int64(0)
	for _, f := range z.File { // en su orden
		name, ok := files[f]
		if !ok {
			continue
		}
		s.progress(idioma.T("Copiando el modpack"), done, total)
		if err := unzipTo(root, f, name); err != nil {
			return err
		}
		done += int64(f.UncompressedSize64)
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if props != nil {
		return s.packProperties(props, fresh)
	}
	return nil
}

// packKeeps dice que archivos de un Server Pack van al servidor.
func packKeeps(rel string) bool {
	low := strings.ToLower(rel)
	dir, rest, inside := strings.Cut(low, "/")
	if inside {
		if dir == "mods" && strings.HasPrefix(rest, provider.Checker) {
			return false // abre ventanas, y aqui los mods ya los eligio el autor
		}
		return !slices.Contains([]string{"libraries", "versions", "logs", "crash-reports", "backups", "java", "jre", ".git", ".fabric", ".mixin.out"}, dir)
	}
	switch filepath.Ext(low) {
	case ".jar", ".sh", ".bat", ".cmd", ".ps1", ".exe", ".command", ".log":
		return false
	}
	return !slices.Contains(packOwn, low) && low != "user_jvm_args.txt"
}

// packProperties toma del modpack solo lo que hace falta para que su mundo salga como es:
// algunos traen su propio tipo de mundo. El resto lo decide quien crea el servidor.
func (s *Server) packProperties(f *zip.File, fresh bool) error {
	tmp, err := os.CreateTemp(s.dir, ".propiedades-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	r, err := f.Open()
	if err != nil {
		tmp.Close()
		return err
	}
	_, err = io.Copy(tmp, io.LimitReader(r, 1<<20))
	r.Close()
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	theirs, err := config.ReadProperties(tmp.Name())
	if err != nil {
		return err
	}
	path := filepath.Join(s.dir, "server.properties")
	mine, err := config.ReadProperties(path)
	if err != nil {
		return err
	}
	set := map[string]string{}
	keys := []string{"max-tick-time", "enable-command-block"}
	if fresh && slices.Contains([]string{"", "normal", "default", "minecraft:normal"}, mine["level-type"]) {
		keys = append(keys, "level-type", "generator-settings")
		if mine["level-seed"] == "" {
			keys = append(keys, "level-seed")
		}
	}
	for _, k := range keys {
		if v := theirs[k]; v != "" {
			set[k] = v
		}
	}
	if theirs["allow-flight"] == "true" {
		set["allow-flight"] = "true"
	}
	if len(set) == 0 {
		return nil
	}
	return config.UpdateProperties(path, set)
}

// checkGaps avisa antes de arrancar si al modpack le faltan mods. Si no, el propio modpack
// abriria una ventana y una pestaña del navegador por cada uno.
func (s *Server) checkGaps() error {
	entries, err := os.ReadDir(filepath.Join(s.dir, "mods"))
	if err != nil {
		return nil // sin mods no hay nada que mirar
	}
	have, checker := map[string]bool{}, false
	for _, e := range entries {
		low := strings.ToLower(e.Name())
		have[low] = true
		checker = checker || strings.HasPrefix(low, provider.Checker) && strings.HasSuffix(low, ".jar")
	}
	if !checker {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(provider.CheckerList)))
	if err != nil {
		return nil
	}
	var names []string
	for _, g := range provider.Gaps(b) {
		if low := strings.ToLower(g.File); !have[low] && !have[low+parked] {
			names = append(names, g.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return fmt.Errorf(idioma.T("a este modpack le faltan %d mods que su autor solo dejó en CurseForge (%s…). Crea otro servidor con su Server Pack: Nuevo servidor > Modpack > Traer de CurseForge [Beta] > Usar un archivo. Para iniciar sin ellos, apaga Missing Mods Checker en la pestaña Mods"),
		len(names), strings.Join(names[:min(3, len(names))], ", "))
}
