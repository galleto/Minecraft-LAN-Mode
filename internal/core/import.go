package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// CreateFromWorld crea un servidor con una copia del mundo w. Si w trae los datos
// de su dueño y owner no esta vacio, se los pasa a ese jugador. Tarda lo que tarde
// la copia; al cancelar o fallar no queda nada a medias.
func (a *App) CreateFromWorld(ctx context.Context, o CreateOptions, w *world.World, owner string, progress func(done, total int64)) (*Server, error) {
	a.mu.Lock()
	if a.closing.Err() != nil {
		a.mu.Unlock()
		return nil, context.Canceled
	}
	a.importing++
	a.imports.Add(1)
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.importing--
		a.mu.Unlock()
		a.imports.Done()
	}()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(a.closing, cancel)()

	id := ""
	if w.HasOwner && owner != "" {
		if err := CheckPlayerName(owner); err != nil {
			return nil, err
		}
		id = offlineUUID(owner)
		if !o.NonPremium {
			var err error
			if id, err = premiumUUID(ctx, owner); err != nil {
				return nil, err
			}
		}
	}
	return a.create(&o, func(dir string) error {
		dst := filepath.Join(dir, "world")
		if err := w.CopyTo(ctx, dst, progress); err != nil {
			return err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		if err := world.FromPaper(root, "world"); err != nil {
			return err
		}
		if id != "" {
			if err := w.GiveOwnerTo(dst, id); err != nil {
				return fmt.Errorf(idioma.T("no se pudieron pasar los datos de %s: %w"), owner, err)
			}
		}
		props := map[string]string{"level-name": "world"}
		if w.Hardcore {
			props["hardcore"] = "true"
		}
		if err := config.UpdateProperties(filepath.Join(dir, "server.properties"), props); err != nil {
			return err
		}
		return ctx.Err()
	})
}

var profileURL = "https://api.mojang.com/users/profiles/minecraft/"

// premiumUUID pregunta a Mojang el identificador de una cuenta premium.
func premiumUUID(ctx context.Context, name string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var p struct{ ID, Name string }
	err := download.JSON(ctx, profileURL+url.PathEscape(name), &p)
	var status *download.StatusError
	if errors.As(err, &status) && (status.Code == http.StatusNotFound || status.Code == http.StatusNoContent) {
		return "", fmt.Errorf(idioma.T("no existe ninguna cuenta premium llamada %s; revisa el nombre o activa \"Permitir no premium\""), name)
	}
	if err != nil {
		return "", fmt.Errorf(idioma.T("no se pudo consultar la cuenta de %s: %w"), name, err)
	}
	h := strings.ToLower(p.ID)
	if len(h) != 32 || strings.Trim(h, "0123456789abcdef") != "" {
		return "", errors.New(idioma.T("Mojang respondió algo inesperado al consultar la cuenta"))
	}
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}
