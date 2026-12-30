// Package provider sabe de donde sale cada tipo de servidor.
package provider

import (
	"context"
	"fmt"

	"github.com/galleto/CraftEnCasa/internal/download"
)

type Version struct {
	ID       string
	Snapshot bool
	Beta     bool // el juego es estable, pero este tipo de servidor aun no
}

// Build es un servidor concreto listo para descargar.
type Build struct {
	Jar       download.File
	Finish    func(jar string) error // retoque del archivo ya verificado; puede ser nil
	Extra     []Extra
	JavaMajor int
}

// Extra es otro archivo que el servidor bajaria solo al arrancar. Tenerlo antes
// permite verificarlo y enseñar el progreso.
type Extra struct {
	download.File
	Path string // dentro de la carpeta del servidor, con "/"
}

type Provider interface {
	ID() string   // identificador que se guarda en el perfil
	Name() string // nombre visible
	About() string
	Versions(ctx context.Context, snapshots bool) ([]Version, error)
	Resolve(ctx context.Context, version string) (Build, error)
}

// All devuelve los tipos de Java disponibles en el orden en que se muestran.
func All() []Provider { return []Provider{vanilla{}, paper{}, fabric{}} }

func Get(id string) (Provider, error) {
	for _, p := range append(All(), bedrock{}) {
		if p.ID() == id {
			return p, nil
		}
	}
	return nil, fmt.Errorf("tipo de servidor desconocido: %q", id)
}
