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
			return o.Label
		}
	}
	return value
}

// Settings son los ajustes que el usuario puede cambiar.
type Settings struct {
	Name       string // tambien es el MOTD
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

	Bedrock     bool // tambien entran celulares y Minecraft para Windows
	BedrockPort int  // 0: se elige solo
}

// NonPremiumWarning se muestra siempre que se activa el modo no premium.
const NonPremiumWarning = "Con \"Permitir no premium\", cualquiera en tu red puede entrar con cualquier nombre, " +
	"incluso el de otro jugador o el de un admin. Úsalo solo en casa."

func DefaultSettings() Settings {
	return Settings{
		Name: "Servidor de la casa", RAMMB: 2048, Port: DefaultPort,
		Gamemode: "survival", Difficulty: "normal", MaxPlayers: 8,
		PvP: true, WorldType: "normal", NonPremium: true,
	}
}

func (s Settings) Validate() error {
	has := func(opts []Option, v string) bool {
		return slices.ContainsFunc(opts, func(o Option) bool { return o.Value == v })
	}
	switch {
	case strings.TrimSpace(s.Name) == "" || len([]rune(s.Name)) > 50 || strings.ContainsFunc(s.Name, isControl):
		return errors.New("el nombre debe tener entre 1 y 50 caracteres")
	case s.RAMMB < 1024 || s.RAMMB > 1<<20:
		return errors.New("la memoria debe ser de al menos 1024 MB")
	case s.Port < 1024 || s.Port > 65535:
		return errors.New("el puerto debe estar entre 1024 y 65535")
	case s.Bedrock && s.BedrockPort != 0 && (s.BedrockPort < 1024 || s.BedrockPort > 65535 || s.BedrockPort == s.Port):
		return errors.New("el puerto para Bedrock no es válido")
	case !has(Gamemodes, s.Gamemode):
		return errors.New("modo de juego no válido")
	case !has(Difficulties, s.Difficulty):
		return errors.New("dificultad no válida")
	case !has(WorldTypes, s.WorldType):
		return errors.New("tipo de mundo no válido")
	case s.MaxPlayers < 1 || s.MaxPlayers > 200:
		return errors.New("el máximo de jugadores debe estar entre 1 y 200")
	case len(s.Seed) > 100 || strings.ContainsFunc(s.Seed, isControl):
		return errors.New("semilla no válida")
	}
	return nil
}

func isControl(r rune) bool { return r < 32 || r == 127 }

func (s Settings) properties(version string) map[string]string {
	worldType := s.WorldType
	if worldType == "large_biomes" && strings.HasPrefix(version, "1.18") {
		worldType = "largebiomes" // nombre anterior a la 1.19
	}
	p := map[string]string{
		"motd":        s.Name,
		"server-port": strconv.Itoa(s.Port),
		"gamemode":    s.Gamemode,
		"difficulty":  s.Difficulty,
		"max-players": strconv.Itoa(s.MaxPlayers),
		"level-seed":  s.Seed,
		"level-type":  worldType,
		"online-mode": strconv.FormatBool(!s.NonPremium),
		"white-list":  strconv.FormatBool(s.Whitelist),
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
	s.Name, s.RAMMB, s.PvP, s.Bedrock, s.BedrockPort = p.Name, p.RAMMB, p.PvP, p.Bedrock, p.BedrockPort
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
	num("max-players", &s.MaxPlayers)
	str("gamemode", &s.Gamemode)
	str("difficulty", &s.Difficulty)
	str("level-seed", &s.Seed)
	str("level-type", &s.WorldType)
	s.WorldType = strings.TrimPrefix(s.WorldType, "minecraft:")
	if s.WorldType == "largebiomes" {
		s.WorldType = "large_biomes"
	}
	if s.WorldType == "default" {
		s.WorldType = "normal"
	}
	if p.Provider == provider.BedrockID {
		s.NonPremium, s.Whitelist = false, props["allow-list"] == "true"
		return s, nil
	}
	if v, ok := props["online-mode"]; ok {
		s.NonPremium = v == "false"
	}
	s.Whitelist = props["white-list"] == "true"
	return s, nil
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
		return fmt.Errorf("%q no es un nombre de jugador válido (letras, números y _, hasta 16)", name)
	}
	return nil
}
