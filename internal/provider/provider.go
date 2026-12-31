// Package provider sabe de donde sale cada tipo de servidor.
package provider

import (
	"context"
	"fmt"
	"slices"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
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

	// Install son las opciones con las que Jar, que es un instalador, prepara el servidor
	// en su carpeta de trabajo. Vacio: Jar es el propio servidor.
	Install []string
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
func All() []Provider {
	return []Provider{vanilla{}, paper{}, purpur{}, fabric{}, neoforge{}, forge{}, quilt{}, arclight{}}
}

// Style agrupa los tipos segun lo que se quiere hacer con el servidor. El primero de
// cada grupo es el recomendado.
type Style struct {
	ID, Name, About string
	World           string // que pasa con el mundo y con los amigos
	Types           []string
}

func Styles() []Style {
	return []Style{
		{"normal", idioma.T("Minecraft normal"), idioma.T("El de siempre, sin nada añadido"), idioma.T("Tus amigos entran con su Minecraft tal cual, y el mundo se puede llevar a cualquier otro tipo."), []string{"vanilla"}},
		{"plugins", idioma.T("Con plugins"), idioma.T("Comandos, protecciones, minijuegos…"), idioma.T("Tus amigos entran con su Minecraft tal cual: los plugins solo están en el servidor. Si después los quitas, el mundo sigue abriendo."), []string{"paper", "purpur"}},
		{"mods", idioma.T("Con mods"), idioma.T("Criaturas, bloques y máquinas nuevas"), idioma.T("Tus amigos necesitan instalar los mismos mods en su Minecraft, con el mismo tipo. Si después quitas un mod, sus bloques y criaturas desaparecen del mundo."), []string{"fabric", "neoforge", "forge", "quilt"}},
		{"both", idioma.T("Plugins y mods"), idioma.T("Las dos cosas. Para quien ya sabe"), idioma.T("Tus amigos necesitan los mismos mods. Mezclar plugins y mods puede dar errores: haz copias del mundo."), []string{"arclight"}},
	}
}

// StyleOf devuelve el grupo de un tipo de servidor.
func StyleOf(serverType string) Style {
	for _, s := range Styles() {
		if slices.Contains(s.Types, serverType) {
			return s
		}
	}
	return Style{}
}

func Get(id string) (Provider, error) {
	for _, p := range append(All(), bedrock{}) {
		if p.ID() == id {
			return p, nil
		}
	}
	return nil, fmt.Errorf(idioma.T("tipo de servidor desconocido: %q"), id)
}
