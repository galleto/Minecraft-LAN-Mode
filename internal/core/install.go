package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/java"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// splitsWorld: Paper y Purpur guardan cada dimension aparte.
func splitsWorld(serverType string) bool { return serverType == "paper" || serverType == "purpur" }

func (s *Server) removeProgram() error {
	for _, f := range []string{jarFile, launchFile} {
		if err := os.Remove(filepath.Join(s.dir, f)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// launchArgs son las opciones de Java que inician el servidor.
func (s *Server) launchArgs(serverType string) ([]string, error) {
	path := s.programFile(serverType)
	if filepath.Base(path) == jarFile {
		return []string{"-jar", jarFile}, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var x struct{ Args []string }
	if err := json.Unmarshal(b, &x); err != nil || len(x.Args) == 0 {
		return nil, fmt.Errorf(idioma.T("el archivo %s está dañado: bórralo e inicia otra vez para reinstalar"), launchFile)
	}
	return x.Args, nil
}

// runInstaller arma el servidor en una carpeta aparte y solo si termina bien lo pasa a la
// del servidor. En dst quedan las opciones para iniciarlo.
func (s *Server) runInstaller(ctx context.Context, b provider.Build, jar, dst string) error {
	program, err := java.Ensure(ctx, s.app.javaDir(), b.JavaMajor, s.progress)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.dir, ".instalando-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	s.say(idioma.T("Instalando ") + b.Jar.Label + idioma.T("; puede tardar unos minutos"))
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	if jar, err = filepath.Abs(jar); err != nil { // el instalador trabaja en otra carpeta
		return err
	}
	cmd := exec.CommandContext(ctx, program, append([]string{"-Djava.awt.headless=true", "-jar", jar}, b.Install...)...)
	cmd.Dir = tmp
	cmd.WaitDelay = 5 * time.Second
	isolate(cmd)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New(idioma.T("la instalación tardó demasiado; revisa tu internet e inténtalo otra vez"))
		}
		return ctx.Err()
	}
	if err != nil {
		lines := strings.Split(strings.TrimSpace(logline.Clean(strings.ReplaceAll(string(out), "\n", " / "))), " / ")
		return fmt.Errorf(idioma.T("no se pudo instalar %s: %s"), b.Jar.Label, strings.Join(lines[max(0, len(lines)-3):], " / "))
	}
	args, err := installedArgs(tmp)
	if err != nil {
		return err
	}
	if err := moveTree(tmp, s.dir); err != nil {
		return err
	}
	x, err := json.Marshal(struct {
		Args []string `json:"args"`
	}{args})
	if err != nil {
		return err
	}
	return config.WriteAtomic(dst, x)
}

// installedArgs mira que dejo el instalador en la carpeta.
func installedArgs(dir string) ([]string, error) {
	name := "unix_args.txt"
	if runtime.GOOS == "windows" {
		name = "win_args.txt"
	}
	for _, p := range []string{"libraries/net/neoforged/neoforge/*/", "libraries/net/minecraftforge/forge/*/"} {
		if found, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(p), name)); len(found) == 1 {
			rel, err := filepath.Rel(dir, found[0])
			if err != nil {
				return nil, err
			}
			return []string{"@" + filepath.ToSlash(rel)}, nil
		}
	}
	const quilt = "quilt-server-launch.jar"
	if _, err := os.Stat(filepath.Join(dir, quilt)); err == nil {
		return []string{"-jar", quilt}, config.WriteAtomic(filepath.Join(dir, "quilt-server-launcher.properties"), []byte("serverJar="+provider.QuiltGame+"\n"))
	}
	found, _ := filepath.Glob(filepath.Join(dir, "forge-*.jar"))
	found = slices.DeleteFunc(found, func(p string) bool { return strings.Contains(filepath.Base(p), "installer") })
	if len(found) == 1 {
		return []string{"-jar", filepath.Base(found[0])}, nil
	}
	return nil, errors.New(idioma.T("el instalador terminó, pero no se encuentra cómo iniciar el servidor"))
}

// moveTree pasa los archivos de from a to, sin tocar los demas que ya hubiera.
func moveTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(dst, 0o755)
		case !d.Type().IsRegular() || strings.HasSuffix(rel, ".log") || strings.HasPrefix(rel, "run."):
			return nil // los .sh y .bat iniciarian el servidor fuera de la app
		}
		return os.Rename(path, dst)
	})
}
