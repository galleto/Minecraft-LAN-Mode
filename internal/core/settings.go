package core

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

const DefaultPort = 25565

// Option es un valor de Minecraft con su nombre en español.
type Option struct{ Value, Label string }

var (
	Gamemodes = []Option{{"survival", "Supervivencia"}, {"creative", "Creativo"}, {"adventure", "Aventura"}, {"spectator", "Espectador"}}

	Difficulties = []Option{{"peaceful", "Pacífico"}, {"easy", "Fácil"}, {"normal", "Normal"}, {"hard", "Difícil"}}

	WorldTypes = []Option{{"normal", "Normal"}, {"flat", "Plano"}, {"large_biomes", "Biomas grandes"}, {"amplified", "Amplificado"}}
)

// Label devuelve el nombre visible de un valor.
func Label(opts []Option, value string) string {
	for _, o := range opts {
		if o.Value == value {
			return idioma.T(o.Label)
		}
	}
	return value
}

// Settings son los ajustes que el usuario puede cambiar.
type Settings struct {
	Name       string
	MOTD       string // mensaje en la lista de servidores; vacio: el nombre
	RAMMB      int
	Port       int
	Gamemode   string
	Difficulty string
	MaxPlayers int
	PvP        bool
	Seed       string
	WorldType  string
	NonPremium bool // online-mode=false
	Whitelist  bool
	Fly        bool // no expulsar a quien vuela: hace falta con muchos mods
	View       int  // distancia de vision, en chunks

	Bedrock     bool // tambien entran celulares y Minecraft para Windows
	BedrockPort int  // 0: se elige solo

	Remote bool // tambien entran desde otras casas; no cambia despues de crearlo
	Sleep  int  // minutos sin nadie para dormirse; 0 es nunca
}

// NonPremiumWarning se muestra siempre que se activa el modo no premium.
const NonPremiumWarning = "Con \"Permitir no premium\", cualquiera en tu red puede entrar con cualquier nombre, " +
	"incluso el de otro jugador o el de un admin. Úsalo solo en casa."

func DefaultSettings() Settings {
	return Settings{
		Name: idioma.T("Servidor de la casa"), RAMMB: 2048, Port: DefaultPort,
		Gamemode: "survival", Difficulty: "normal", MaxPlayers: 8,
		PvP: true, WorldType: "normal", NonPremium: true, Whitelist: true, View: 10,
	}
}

// modWorld es un tipo de mundo que agrega un mod, como "lostcities:lostcities".
var modWorld = regexp.MustCompile(`^[a-z0-9_.-]+(:[a-z0-9_./-]+)?$`)

func (s Settings) Validate() error {
	has := func(opts []Option, v string) bool {
		return slices.ContainsFunc(opts, func(o Option) bool { return o.Value == v })
	}
	switch {
	case strings.TrimSpace(s.Name) == "" || len([]rune(s.Name)) > 50 || strings.ContainsFunc(s.Name, isControl):
		return errors.New(idioma.T("el nombre debe tener entre 1 y 50 caracteres"))
	case len([]rune(s.MOTD)) > 150 || strings.Count(s.MOTD, "\n") > 1 || strings.ContainsFunc(strings.ReplaceAll(s.MOTD, "\n", ""), isControl):
		return errors.New(idioma.T("el mensaje puede tener dos líneas y hasta 150 caracteres"))
	case s.View < 3 || s.View > 32:
		return errors.New(idioma.T("la distancia de visión debe estar entre 3 y 32"))
	case s.Sleep < 0 || s.Sleep > 1440:
		return errors.New(idioma.T("el tiempo para dormirse debe estar entre 0 y 1440 minutos"))
	case s.RAMMB < 1024 || s.RAMMB > 1<<20:
		return errors.New(idioma.T("la memoria debe ser de al menos 1024 MB"))
	case s.Port < 1024 || s.Port > 65535:
		return errors.New(idioma.T("el puerto debe estar entre 1024 y 65535"))
	case s.Bedrock && s.BedrockPort != 0 && (s.BedrockPort < 1024 || s.BedrockPort > 65535 || s.BedrockPort == s.Port):
		return errors.New(idioma.T("el puerto para Bedrock no es válido"))
	case !has(Gamemodes, s.Gamemode):
		return errors.New(idioma.T("modo de juego no válido"))
	case !has(Difficulties, s.Difficulty):
		return errors.New(idioma.T("dificultad no válida"))
	case !has(WorldTypes, s.WorldType) && !modWorld.MatchString(s.WorldType):
		return errors.New(idioma.T("tipo de mundo no válido"))
	case s.MaxPlayers < 1 || s.MaxPlayers > 200:
		return errors.New(idioma.T("el máximo de jugadores debe estar entre 1 y 200"))
	case len(s.Seed) > 100 || strings.ContainsFunc(s.Seed, isControl):
		return errors.New(idioma.T("semilla no válida"))
	}
	return nil
}

func isControl(r rune) bool { return r < 32 || r == 127 }

func (s Settings) properties(version string) map[string]string {
	worldType := s.WorldType
	if worldType == "large_biomes" && (strings.HasPrefix(version, "1.18") || !atLeast(version, 1, 18)) && !snapshotRE.MatchString(version) {
		worldType = "largebiomes" // nombre anterior a la 1.19
	}
	if !atLeast(version, 1, 19) && !snapshotRE.MatchString(version) && worldType == "normal" {
		worldType = "default"
	}
	gamemode, difficulty := s.Gamemode, s.Difficulty
	if !atLeast(version, 1, 14) && !snapshotRE.MatchString(version) { // antes eran numeros
		gamemode, difficulty = index(Gamemodes, gamemode), index(Difficulties, difficulty)
	}
	motd := s.MOTD
	if motd == "" {
		motd = s.Name
	}
	p := map[string]string{
		"motd":        motd,
		"server-port": strconv.Itoa(s.Port),
		"gamemode":    gamemode,
		"difficulty":  difficulty,
		"max-players": strconv.Itoa(s.MaxPlayers),
		"level-seed":  s.Seed,
		"level-type":  worldType,
		"online-mode": strconv.FormatBool(!s.NonPremium),
		"white-list":  strconv.FormatBool(s.Whitelist || s.Remote),

		"allow-flight":  strconv.FormatBool(s.Fly),
		"view-distance": strconv.Itoa(s.View),
	}
	if !pvpIsGamerule(version) {
		p["pvp"] = strconv.FormatBool(s.PvP)
	}
	return p
}

// readSettings toma server.properties como fuente real, por si se edito a mano.
func readSettings(dir string, p profile) (Settings, error) {
	props, err := config.ReadProperties(filepath.Join(dir, "server.properties"))
	if err != nil {
		return Settings{}, err
	}
	s := DefaultSettings()
	s.Name, s.RAMMB, s.PvP, s.Bedrock, s.BedrockPort, s.Remote, s.Sleep = p.Name, p.RAMMB, p.PvP, p.Bedrock, p.BedrockPort, p.Remote, p.Sleep
	str := func(k string, dst *string) {
		if v, ok := props[k]; ok && v != "" {
			*dst = v
		}
	}
	num := func(k string, dst *int) {
		if n, err := strconv.Atoi(props[k]); err == nil {
			*dst = n
		}
	}
	num("server-port", &s.Port)
	if p.Inner != 0 && s.Port == p.Inner {
		s.Port = p.Port
	}
	num("max-players", &s.MaxPlayers)
	num("view-distance", &s.View)
	s.Fly = props["allow-flight"] == "true"
	str("gamemode", &s.Gamemode)
	str("difficulty", &s.Difficulty)
	str("level-seed", &s.Seed)
	str("level-type", &s.WorldType)
	s.WorldType = strings.TrimPrefix(s.WorldType, "minecraft:")
	s.Gamemode, s.Difficulty = named(Gamemodes, s.Gamemode), named(Difficulties, s.Difficulty)
	s.WorldType = strings.ToLower(s.WorldType)
	if m := props["motd"]; p.Provider != provider.BedrockID && m != s.Name {
		s.MOTD = m
	}
	if s.WorldType == "largebiomes" {
		s.WorldType = "large_biomes"
	}
	if s.WorldType == "default" {
		s.WorldType = "normal"
	}
	if p.Provider == provider.BedrockID {
		s.NonPremium, s.Whitelist = false, props["allow-list"] == "true" || p.Remote
		return s, nil
	}
	if v, ok := props["online-mode"]; ok {
		s.NonPremium = v == "false"
	}
	s.Whitelist = props["white-list"] == "true" || p.Remote
	return s, nil
}

func index(opts []Option, value string) string {
	return strconv.Itoa(max(0, slices.IndexFunc(opts, func(o Option) bool { return o.Value == value })))
}

// named deshace index.
func named(opts []Option, value string) string {
	if i, err := strconv.Atoi(value); err == nil && i >= 0 && i < len(opts) {
		return opts[i].Value
	}
	return value
}

var snapshotRE = regexp.MustCompile(`^(\d\d)w(\d\d)`)

// pvpIsGamerule: desde la 1.21.9 (snapshot 25w35a) el PvP ya no esta en
// server.properties, sino que es una regla del juego.
func pvpIsGamerule(version string) bool {
	if m := snapshotRE.FindStringSubmatch(version); m != nil {
		return m[1]+m[2] >= "2535"
	}
	return atLeast(version, 1, 21, 9)
}

// atLeast compara versiones como 1.21.9 o 26.4-rc-1.
func atLeast(version string, want ...int) bool {
	base, _, _ := strings.Cut(version, "-")
	var n [3]int
	for i, part := range strings.SplitN(base, ".", 3) {
		n[i], _ = strconv.Atoi(part)
	}
	return slices.Compare(n[:], want) >= 0
}

// El punto inicial es de los jugadores de Bedrock.
var playerRE = regexp.MustCompile(`^(?:[A-Za-z0-9_]|\.[A-Za-z0-9_])[A-Za-z0-9_]{0,15}$`)

// CheckPlayerName evita que un nombre inyecte otros argumentos en un comando.
func CheckPlayerName(name string) error {
	if !playerRE.MatchString(name) {
		return fmt.Errorf(idioma.T("%q no es un nombre de jugador válido (letras, números y _, hasta 16)"), name)
	}
	return nil
}
