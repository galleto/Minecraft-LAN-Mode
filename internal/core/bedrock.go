package core

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// Los jugadores de Bedrock entran a un servidor Paper gracias a Geyser y Floodgate.

const (
	DefaultBedrockPort = 19132 // el que Bedrock propone al añadir un servidor
	parked             = ".apagado"
)

const (
	BedrockTitle = "Dejar entrar a Bedrock"
	BedrockShort = "Celulares, tablets y Minecraft para Windows"
	BedrockAsk   = "Se instalarán Geyser y Floodgate, dos plugins gratuitos, y se guardará antes una copia del mundo si ya existe. " +
		"Los de Bedrock entran con su cuenta de Microsoft y no necesitan comprar Java. Su nombre lleva un punto delante."
	BedrockHow = "Jugar > Servidores > Agregar servidor. " +
		"La primera vez preguntará si confías en el servidor."
	BedrockConsoles = "Xbox, PlayStation y Switch no dejan escribir una dirección: necesitan otra app que les muestre el servidor."
)

// BedrockReason explica por que un servidor no admite jugadores de Bedrock; vacio si puede.
func BedrockReason(serverType, version string) string {
	switch {
	case serverType == "vanilla":
		return idioma.T("necesita Paper; actívalo en la pantalla principal del servidor y la app lo cambia sola")
	case provider.BedrockMods(serverType):
		if !atLeast(version, 26, 1, 0) {
			return idioma.T("con mods necesita la versión más reciente de Minecraft")
		}
		return ""
	case serverType != "paper":
		return idioma.T("solo funciona con Paper, Fabric o NeoForge; puedes usar \"Cambiar tipo\"")
	case !atLeast(version, 1, 20, 5):
		return idioma.T("necesita Minecraft 1.20.5 o más reciente")
	}
	return ""
}

// bedrockProblem comprueba ademas, con internet, la version que pide Geyser con mods.
func bedrockProblem(ctx context.Context, serverType, version string) string {
	why := BedrockReason(serverType, version)
	if why != "" || !provider.BedrockMods(serverType) {
		return why
	}
	if need, err := provider.BedrockModVersion(ctx, serverType); err == nil && need != version {
		return idioma.T("con mods necesita Minecraft ") + need + idioma.T(", y este servidor es ") + version
	}
	return ""
}

// Al crear un servidor se elige primero desde donde se juega.
const (
	EditionAsk      = "¿En qué Minecraft juegas tú?"
	JavaEdition     = "Minecraft Java, en PC, Mac o Linux"
	BedrockEdition  = "Celular, tablet o PC con Windows"
	AddBedrock      = "¿Quieres que entren los de Bedrock?"
	AddJava         = "¿Quieres que entren los de Java?"
	AddJavaHelp     = "Todos en el mismo mundo. Se elige ahora: después no se puede cambiar"
	BedrockPure     = "Se usará el servidor oficial de Bedrock, de Mojang. Se actualiza solo al iniciar, igual que los celulares."
	BedrockAccounts = "Entran con su cuenta de Microsoft, que es gratuita"
	BothOK          = "Con plugins no hay problema: los de Bedrock entran con su Minecraft tal cual."
	BothMods        = "Ojo con los mods: en Bedrock no se pueden instalar. Funcionan los que solo van en el servidor, con Fabric o NeoForge. Con los que agregan bloques o criaturas, o con Forge, los de Bedrock no pueden entrar."
	BedrockBeta     = "Beta. Es para Minecraft de Windows, Android, iPhone y consolas. Ya se jugó desde PC y celular; en Xbox, PlayStation y Switch todavía falta probarlo, y no traen dónde escribir una dirección."
	BedrockUses     = "Se usará Paper, el tipo de servidor que permite juntar a Java y Bedrock."
	BedrockModsHelp = "En Bedrock no se pueden instalar mods de Java. Por eso aquí solo salen los que funcionan en el servidor: rendimiento, comandos, comodidades… " +
		"Los que agregan criaturas o bloques, como Cobblemon, solo sirven si todos juegan en Java."
)

// CanOfferBedrock indica si basta un boton para dejar entrar a los de Bedrock.
func (s *Server) CanOfferBedrock() bool {
	set, err := s.Settings()
	v := s.Snapshot()
	return err == nil && !set.Bedrock && (v.Provider == "vanilla" || v.Provider == "paper") && BedrockReason("paper", v.Version) == ""
}

// BedrockAskText explica lo que hara LetBedrockIn.
func (s *Server) BedrockAskText() string {
	if s.Snapshot().Provider == "vanilla" {
		return idioma.T("Tu servidor pasará de Vanilla a Paper, que permite juntar a los dos; el mundo se conserva. ") + idioma.T(BedrockAsk)
	}
	return idioma.T(BedrockAsk)
}

// LetBedrockIn hace en segundo plano todo lo necesario, incluido pasar a Paper.
func (s *Server) LetBedrockIn() error {
	if !s.CanOfferBedrock() {
		return errors.New(idioma.T("este servidor no puede recibir jugadores de Bedrock"))
	}
	ctx, err := s.begin(idioma.T("Preparando la entrada de Bedrock"))
	if err != nil {
		return err
	}
	go func() { s.finish(s.letBedrockIn(ctx)) }()
	return nil
}

func (s *Server) letBedrockIn(ctx context.Context) (string, error) {
	message := idioma.T("Listo: al iniciar el servidor podrán entrar los de Bedrock.")
	if v := s.Snapshot(); v.Provider == "vanilla" {
		paper, err := provider.Get("paper")
		if err != nil {
			return "", err
		}
		changed, err := s.change(ctx, paper, v.Version)
		if err != nil {
			return "", err
		}
		message += " " + changed
	} else if s.HasWorld() {
		s.say(idioma.T("Copiando el mundo"))
		path, err := s.backupWorld(ctx, idioma.T("antes de dejar entrar a Bedrock"))
		if err != nil {
			return "", err
		}
		message += idioma.T(" Copia del mundo: ") + path
	}
	set, err := s.Settings()
	if err != nil {
		return "", err
	}
	if err := s.parkBedrock(false); err != nil {
		return "", err
	}
	set.Bedrock = true
	return message, s.write(set)
}

// bridgeDir es la carpeta donde van Geyser y Floodgate.
func (s *Server) bridgeDir() string {
	if provider.BedrockMods(s.Snapshot().Provider) {
		return "mods"
	}
	return "plugins"
}

func (s *Server) pluginsDir() string { return filepath.Join(s.dir, s.bridgeDir()) }

// findPlugin busca un plugin instalado, tambien si lo puso el usuario con otro nombre:
// dos copias del mismo impiden arrancar.
func (s *Server) findPlugin(name, ext string) string {
	re := regexp.MustCompile(`(?i)^(?:geyser-(?:fabric|neoforge)-)?` + name + `([-_ ]?(spigot|bukkit|paper|fabric|neoforge))?([-_ ]?v?\d.*)?\.jar` + regexp.QuoteMeta(ext) + `$`)
	entries, _ := os.ReadDir(s.pluginsDir())
	for _, e := range entries {
		if e.Type().IsRegular() && re.MatchString(e.Name()) {
			return filepath.Join(s.pluginsDir(), e.Name())
		}
	}
	return ""
}

// parkBedrock apaga los plugins sin borrarlos, o los vuelve a encender.
func (s *Server) parkBedrock(off bool) error {
	for _, name := range []string{"geyser", "floodgate"} {
		on, away := s.findPlugin(name, ""), s.findPlugin(name, parked)
		var err error
		switch {
		case off && on != "":
			err = os.Rename(on, on+parked)
		case !off && on == "" && away != "":
			err = os.Rename(away, strings.TrimSuffix(away, parked))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// prepareBedrock pone al dia los plugins y su configuracion, y devuelve el puerto.
// Bedrock se actualiza solo en los celulares, asi que Geyser se revisa en cada inicio.
func (s *Server) prepareBedrock(ctx context.Context, set Settings) (int, error) {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	s.say(idioma.T("Revisando lo necesario para Bedrock"))
	var plugins []provider.Plugin
	var err error
	if provider.BedrockMods(p.Provider) {
		err = s.bedrockMods(ctx, p)
	} else {
		plugins, err = provider.BedrockPlugins(ctx, p.Version)
	}
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		// Sin internet sirve lo que ya este instalado.
		if s.findPlugin("geyser", "") == "" || s.findPlugin("floodgate", "") == "" || errors.Is(err, errBedrockVersion) {
			return 0, err
		}
	}
	s.mu.Lock()
	p = s.profile // puede haber mods nuevos
	s.mu.Unlock()
	for _, x := range plugins {
		path := s.findPlugin(x.Name, "")
		if path == "" && x.Optional {
			continue
		}
		if path == "" {
			path = filepath.Join(s.pluginsDir(), x.Save)
		} else if sameHash(path, x.HashAlgo, x.Hash) {
			continue
		}
		if err := download.Fetch(ctx, x.File, path, s.progress); err != nil {
			return 0, err
		}
	}

	port := set.BedrockPort
	if port == 0 {
		port = DefaultBedrockPort
	}
	used := s.app.usedPorts(s)
	for port == set.Port || used[port] || lan.PortBusy(port) || lan.UDPBusy(port) {
		port++
	}
	if port > 65535 {
		return 0, errors.New(idioma.T("no hay un puerto libre para Bedrock"))
	}
	if port != p.BedrockPort {
		p.BedrockPort = port
		if err := s.saveProfile(p); err != nil {
			return 0, err
		}
	}
	return port, s.configureBedrock(set, port)
}

var errBedrockVersion = idioma.Error("para que entren los de Bedrock")

// bedrockMods instala o pone al dia Geyser y Floodgate como mods.
func (s *Server) bedrockMods(ctx context.Context, p profile) error {
	if why := bedrockProblem(ctx, p.Provider, p.Version); why != "" {
		return fmt.Errorf(idioma.T("%w, %s. Cambia la versión, o desactiva la entrada de Bedrock en Ajustes"), errBedrockVersion, strings.TrimPrefix(why, idioma.T("con mods ")))
	}
	have := map[string]bool{}
	for _, a := range s.Addons() {
		if a.ID != "" && a.On {
			have[a.ID] = true
		}
	}
	for _, id := range []string{provider.GeyserMod, provider.FloodgateMod} {
		files, err := provider.ResolveAddon(ctx, p.Provider, p.Version, "mods", id, have)
		if err != nil {
			return err
		}
		if _, err := s.fetchNew(ctx, "mods", files, true); err != nil {
			return err
		}
		for _, f := range files {
			have[f.ID] = true
		}
	}
	return nil
}

func (s *Server) configureBedrock(set Settings, port int) error {
	folder, stats := filepath.Join("plugins", "Geyser-Spigot"), filepath.Join("plugins", "bStats")
	if id := s.Snapshot().Provider; provider.BedrockMods(id) {
		folder, stats = filepath.Join("config", "Geyser-"+map[string]string{"fabric": "Fabric", "neoforge": "NeoForge"}[id]), filepath.Join("config", "bStats")
	}
	geyser := filepath.Join(s.dir, folder, "config.yml")
	if _, err := os.Stat(geyser); os.IsNotExist(err) && provider.BedrockMods(s.Snapshot().Provider) {
		// Como mod trae sus propias estadisticas de uso, aparte de bStats.
		if err := config.UpdateYAML(geyser, config.YAMLValue{Path: "enable-metrics", Value: false}); err != nil {
			return err
		}
	}
	if err := config.UpdateYAML(geyser,
		config.YAMLValue{Path: "bedrock.address", Value: "0.0.0.0"},
		config.YAMLValue{Path: "bedrock.port", Value: port},
		config.YAMLValue{Path: "bedrock.webrtc-port", Value: 0},
		config.YAMLValue{Path: "bedrock.transport", Value: "nethernet"},
		config.YAMLValue{Path: "bedrock.clone-remote-port", Value: false},
		// Solo red local: ni averiguar la direccion publica ni registrarse en un servicio
		// de fuera, que Geyser usa por su cuenta si algo falla.
		config.YAMLValue{Path: "bedrock.signaling.mode", Value: "builtin"},
		config.YAMLValue{Path: "bedrock.signaling.stun-discovery", Value: false},
		config.YAMLValue{Path: "bedrock.signaling.nxs.endpoint", Value: "http://127.0.0.1:9"},
		config.YAMLValue{Path: "java.auth-type", Value: "floodgate"},
		config.YAMLValue{Path: "gameplay.server-name", Value: set.Name},
	); err != nil {
		return err
	}
	// Estadisticas de uso de los plugins. Si el usuario las cambio a mano, se respeta.
	stats = filepath.Join(s.dir, stats, "config.yml")
	if _, err := os.Stat(stats); os.IsNotExist(err) {
		return config.UpdateYAML(stats, config.YAMLValue{Path: "enabled", Value: false})
	}
	return nil
}

func sameHash(path, algo, want string) bool {
	var h hash.Hash
	switch algo {
	case "sha256":
		h = sha256.New()
	case "sha512":
		h = sha512.New()
	default:
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = io.Copy(h, f)
	return err == nil && strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want)
}

// usedPorts son los que tienen asignados los demas servidores.
func (a *App) usedPorts(except *Server) map[int]bool {
	used := map[int]bool{}
	for _, s := range a.Servers() {
		if s == except {
			continue
		}
		if set, err := s.Settings(); err == nil {
			used[set.Port] = true
			used[s.Snapshot().FarPort] = true
			s.mu.Lock()
			used[s.profile.Inner] = true
			s.mu.Unlock()
			if set.Bedrock {
				used[set.BedrockPort] = true
			}
		}
	}
	return used
}

// BedrockAddress es la direccion y el puerto, que Bedrock pide por separado.
func BedrockAddress(ip string, port int) string {
	return ip + idioma.T("  puerto ") + strconv.Itoa(port)
}
