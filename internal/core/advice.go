package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/galleto/Minecraft-LAN-Mode/internal/logline"
	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
	"github.com/galleto/Minecraft-LAN-Mode/internal/world"
)

// Textos y calculos que la ventana y la terminal muestran igual.

const SnapshotWarning = "Las snapshots son versiones de prueba: pueden fallar o dañar el mundo."

const OwnerQuestion = "Este mundo guarda el inventario y la posición de su dueño. ¿Cuál es tu nombre de jugador? " +
	"Escríbelo igual que en el juego, con sus mayúsculas. Déjalo vacío si no quieres conservarlos."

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
	if w.ServerType != "" {
		out = append(out, "Este mundo viene de un servidor "+show(w.ServerType)+
			", que puede guardar el Nether y el End en otras carpetas. Solo se importa la que elegiste.")
	}
	return out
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
