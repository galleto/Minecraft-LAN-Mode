package core

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// Textos y calculos que la ventana y la terminal muestran igual.

const SnapshotWarning = "Las snapshots son versiones de prueba: pueden fallar o dañar el mundo."

const OwnerQuestion = "Este mundo guarda el inventario y la posición de su dueño. ¿Cuál es tu nombre de jugador? " +
	"Escríbelo igual que en el juego, con sus mayúsculas. Déjalo vacío si no quieres conservarlos."

// TypesText ayuda a elegir el tipo de servidor.
const TypesText = "Tus amigos entran igual a cualquiera de los tres. Puedes cambiarlo más adelante."

// ImportRisks son los avisos que hay que aceptar antes de crear un servidor con el
// mundo w en esa version. Con w nil no hay ninguno.
func ImportRisks(all []provider.Version, version, serverType string, w *world.World) []string {
	if w == nil {
		return nil
	}
	show := func(s string) string { return logline.Clean(strings.ToValidUTF8(s, "?")) }
	var out []string
	if version != "" && provider.OlderThanWorld(all, version, w.Version, w.DataVersion) {
		from := show(w.Version)
		if from == "" {
			from = "versión desconocida"
		}
		out = append(out, fmt.Sprintf("La versión %s es más antigua que tu mundo (%s): lo más probable es que no abra o pierda cosas.", version, from))
	}
	if len(w.Mods) > 0 {
		out = append(out, "Este mundo parece usar mods ("+show(strings.Join(w.Mods, ", "))+"). El servidor es "+serverType+
			", sin mods: lo que venga de ellos puede desaparecer o impedir que abra.")
	}
	if v, ok := provider.Find(all, version); ok && v.Beta {
		out = append(out, BetaWarning(serverType, version))
	}
	if w.NoDims {
		out = append(out, "Este mundo viene de un servidor "+show(w.ServerType)+
			", que guarda el Nether y el End en carpetas aparte, y no están junto a él: empezarán de cero.")
	}
	return out
}

// BetaWarning avisa de que ese tipo de servidor aun no da por buena la version.
func BetaWarning(serverType, version string) string {
	return serverType + " para la " + version + " todavía está en pruebas y puede fallar."
}

// VersionRisks avisa de una version de prueba, si lo es.
func VersionRisks(all []provider.Version, serverType, version string) []string {
	switch v, _ := provider.Find(all, version); {
	case v.Snapshot:
		return []string{SnapshotWarning}
	case v.Beta:
		return []string{BetaWarning(serverType, version)}
	}
	return nil
}

// Change describe un cambio de tipo o de version antes de hacerlo.
type Change struct {
	Title, Text, Button string
	Risks               []string
	Older               bool
}

// DescribeChange prepara la confirmacion. all son las versiones del tipo nuevo.
func (s *Server) DescribeChange(all []provider.Version, to provider.Provider, version string) Change {
	v := s.Snapshot()
	from := v.Provider
	if p, err := provider.Get(v.Provider); err == nil {
		from = p.Name()
	}
	c := Change{Title: "Cambiar versión", Button: "Cambiar a " + version,
		Text: fmt.Sprintf("Vas a cambiar de %s %s a %s %s.", from, v.Version, to.Name(), version)}
	switch {
	case to.ID() != v.Provider:
		c.Title, c.Button = "Cambiar tipo de servidor", "Cambiar a "+to.Name()
	case version == v.Version:
		c.Title, c.Button = "Actualizar "+to.Name(), "Actualizar"
		c.Text = fmt.Sprintf("Se descargará la compilación más reciente de %s para la %s.", to.Name(), version)
	}
	if s.HasWorld() {
		c.Text += " Antes se guarda una copia del mundo."
		if version != v.Version && provider.IsDowngrade(all, v.Version, version) {
			c.Older = true
			c.Risks = append(c.Risks, "Es una versión más antigua: lo más probable es que este mundo no abra o pierda cosas. "+
				"Si no abre, restaura la copia desde \"Copias\". Para jugar en la "+version+" es mejor crear otro servidor.")
		}
	}
	if to.ID() != v.Provider {
		switch {
		case v.Provider == "paper" && s.hasFiles("plugins", ".jar"):
			c.Risks = append(c.Risks, "Los plugins solo funcionan en Paper: dejarán de usarse.")
		case v.Provider == "fabric" && s.hasFiles("mods", ".jar"):
			c.Risks = append(c.Risks, "Los mods solo funcionan en Fabric: lo que venga de ellos desaparecerá del mundo.")
		}
	}
	if set, err := s.Settings(); err == nil && set.Bedrock && BedrockReason(to.ID(), version) != "" {
		c.Risks = append(c.Risks, "Los jugadores de Bedrock dejarán de poder entrar.")
	}
	c.Risks = append(c.Risks, VersionRisks(all, to.Name(), version)...)
	if version != v.Version {
		c.Text += " Tus amigos tendrán que usar la misma versión."
	}
	return c
}

func (s *Server) hasFiles(dir, ext string) bool {
	found, _ := filepath.Glob(filepath.Join(s.dir, dir, "*"+ext))
	return len(found) > 0
}

// ForWorld ajusta el nombre, el modo y la dificultad a los del mundo.
func (s Settings) ForWorld(w *world.World) Settings {
	next := s
	next.Name = logline.Clean(strings.ToValidUTF8(w.Name, "?"))
	if r := []rune(next.Name); len(r) > 50 {
		next.Name = string(r[:50])
	}
	if next.Validate() != nil {
		next.Name = s.Name
	}
	if w.Gamemode != "" {
		next.Gamemode = w.Gamemode
	}
	if w.Difficulty != "" {
		next.Difficulty = w.Difficulty
	}
	return next
}

// Size escribe un tamaño en bytes de forma legible.
func Size(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", max(1, n>>10))
	}
	if n < 1<<30 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

// Ask ejecuta send y espera un momento la primera respuesta del servidor. Puede
// tardar hasta 3 segundos; sin respuesta devuelve "".
func (s *Server) Ask(send func() error) (string, error) {
	reply := make(chan string, 1)
	cancel := s.app.Subscribe(func(e Event) {
		if e.Kind == EventLog && e.Server == s {
			select {
			case reply <- e.Line:
			default:
			}
		}
	})
	defer cancel()
	if err := send(); err != nil {
		return "", err
	}
	select {
	case line := <-reply:
		return logline.Parse(line).Text, nil
	case <-time.After(3 * time.Second):
		return "", nil
	}
}
