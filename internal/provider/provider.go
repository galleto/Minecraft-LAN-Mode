// Package provider sabe de donde sale cada tipo de servidor.
// Paper y Fabric se añaden implementando la misma interfaz.
package provider

import (
	"context"
	"fmt"

	"github.com/galleto/Minecraft-LAN-Mode/internal/download"
)

type Version struct {
	ID       string
	Snapshot bool
}

// Build es un servidor concreto listo para descargar.
type Build struct {
	Jar       download.File
	JavaMajor int
}

type Provider interface {
	ID() string   // identificador que se guarda en el perfil
	Name() string // nombre visible
	Versions(ctx context.Context, snapshots bool) ([]Version, error)
	Resolve(ctx context.Context, version string) (Build, error)
}

// All devuelve los tipos disponibles en el orden en que se muestran.
func All() []Provider { return []Provider{vanilla{}} }

func Get(id string) (Provider, error) {
	for _, p := range All() {
		if p.ID() == id {
			return p, nil
		}
	}
	return nil, fmt.Errorf("tipo de servidor desconocido: %q", id)
}
