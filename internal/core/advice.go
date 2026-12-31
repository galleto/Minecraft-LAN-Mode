package core

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// Textos y calculos que la ventana y la terminal muestran igual.

const SnapshotWarning = "Las snapshots son versiones de prueba: pueden fallar o dañar el mundo."

// OldWarning es para las anteriores a la 1.18.1.
const OldWarning = "Es una versión antigua, ya sin mantenimiento. La app usa las versiones con el arreglo de seguridad de Log4j, pero juega solo con gente de confianza."

func usesMods(name string) bool {
	for _, p := range provider.All() {
		if p.Name() == name {
			_, ok := provider.AddonKindIn(p.ID(), "mods")
			return ok
		}
	}
	return false
}

const OwnerQuestion = "Este mundo guarda el inventario y la posición de su dueño. ¿Cuál es tu nombre de jugador? " +
	"Escríbelo igual que en el juego, con sus mayúsculas. Déjalo vacío si no quieres conservarlos."

// TypesText ayuda a elegir el tipo de servidor.
const TypesText = "Puedes cambiarlo más adelante: el mundo se conserva y antes se guarda una copia."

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
			from = idioma.T("versión desconocida")
		}
		out = append(out, fmt.Sprintf(idioma.T("La versión %s es más antigua que tu mundo (%s): lo más probable es que no abra o pierda cosas."), version, from))
	}
	if len(w.Mods) > 0 && usesMods(serverType) {
		out = append(out, idioma.T("Este mundo parece usar mods (")+show(strings.Join(w.Mods, ", "))+idioma.T("). Pon los mismos en el servidor antes de iniciarlo: lo que venga de los que falten desaparecerá."))
	} else if len(w.Mods) > 0 {
		out = append(out, idioma.T("Este mundo parece usar mods (")+show(strings.Join(w.Mods, ", "))+idioma.T("). El servidor es ")+serverType+
			idioma.T(", sin mods: lo que venga de ellos puede desaparecer o impedir que abra."))
	}
	if v, ok := provider.Find(all, version); ok && v.Beta {
		out = append(out, BetaWarning(serverType, version))
	}
	if w.NoDims {
		out = append(out, idioma.T("Este mundo viene de un servidor ")+show(w.ServerType)+
			idioma.T(", que guarda el Nether y el End en carpetas aparte, y no están junto a él: empezarán de cero."))
	}
	return out
}

// BetaWarning avisa de que ese tipo de servidor aun no da por buena la version.
func BetaWarning(serverType, version string) string {
	return serverType + idioma.T(" para la ") + version + idioma.T(" todavía está en pruebas y puede fallar.")
}

// VersionRisks avisa de una version de prueba, si lo es.
func VersionRisks(all []provider.Version, serverType, version string) []string {
	switch v, _ := provider.Find(all, version); {
	case v.Snapshot:
		return []string{idioma.T(SnapshotWarning)}
	case v.Beta:
		return []string{BetaWarning(serverType, version)}
	case provider.IsOld(version):
		return []string{idioma.T(OldWarning)}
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
	c := Change{Title: idioma.T("Cambiar versión"), Button: idioma.T("Cambiar a ") + version,
		Text: fmt.Sprintf(idioma.T("Vas a cambiar de %s %s a %s %s."), from, v.Version, to.Name(), version)}
	switch {
	case to.ID() != v.Provider:
		c.Title, c.Button = idioma.T("Cambiar tipo de servidor"), idioma.T("Cambiar a ")+to.Name()
	case version == v.Version:
		c.Title, c.Button = idioma.T("Actualizar ")+to.Name(), idioma.T("Actualizar")
		c.Text = fmt.Sprintf(idioma.T("Se descargará la compilación más reciente de %s para la %s."), to.Name(), version)
	}
	if s.HasWorld() {
		c.Text += idioma.T(" Antes se guarda una copia del mundo.")
		if version != v.Version && provider.IsDowngrade(all, v.Version, version) {
			c.Older = true
			c.Risks = append(c.Risks, idioma.T("Es una versión más antigua: lo más probable es que este mundo no abra o pierda cosas. ")+
				idioma.T("Si no abre, restaura la copia desde \"Copias\". Para jugar en la ")+version+idioma.T(" es mejor crear otro servidor."))
		}
	}
	if to.ID() != v.Provider {
		now, next := provider.StyleOf(v.Provider), provider.StyleOf(to.ID())
		if _, keeps := provider.AddonKindIn(to.ID(), "plugins"); !keeps && s.hasFiles("plugins", ".jar") {
			c.Risks = append(c.Risks, to.Name()+idioma.T(" no usa plugins: los que tienes dejarán de funcionar."))
		}
		if s.hasFiles("mods", ".jar") && !(v.Provider == "fabric" && to.ID() == "quilt") {
			if _, keeps := provider.AddonKindIn(to.ID(), "mods"); keeps {
				c.Risks = append(c.Risks, idioma.T("Los mods de ")+from+idioma.T(" no suelen funcionar en ")+to.Name()+idioma.T(": tendrás que buscarlos otra vez, y puede que no inicie hasta que quites los de antes."))
			} else {
				c.Risks = append(c.Risks, to.Name()+idioma.T(" no usa mods: lo que venga de ellos desaparecerá del mundo."))
			}
		}
		if now.ID != next.ID {
			c.Text += " " + next.World
		}
	}
	if to.ID() == v.Provider && version != v.Version && len(s.Addons()) > 0 {
		c.Risks = append(c.Risks, idioma.T("Tus ")+provider.AddonsFor(v.Provider)[0].Many+idioma.T(" pueden no funcionar en la ")+version+idioma.T(". Después del cambio, pulsa \"Actualizar todos\" en su pestaña."))
	}
	if set, err := s.Settings(); err == nil && set.Bedrock && BedrockReason(to.ID(), version) != "" {
		c.Risks = append(c.Risks, idioma.T("Los jugadores de Bedrock dejarán de poder entrar."))
	} else if err == nil && set.Bedrock && provider.BedrockMods(to.ID()) {
		c.Risks = append(c.Risks, idioma.T("En ")+to.Name()+idioma.T(", los de Bedrock solo entran con la versión de Minecraft que pide Geyser. Si la ")+version+idioma.T(" no lo es, dejarán de poder entrar."))
	}
	c.Risks = append(c.Risks, VersionRisks(all, to.Name(), version)...)
	if version != v.Version {
		c.Text += idioma.T(" Tus amigos tendrán que usar la misma versión.")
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
