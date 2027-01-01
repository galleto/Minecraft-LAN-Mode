package core

import (
	"archive/zip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/galleto/CraftEnCasa/internal/backup"
	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/doorman"
	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// El servidor oficial de Bedrock no usa Java: es un programa con sus propios comandos.

const bedrockMark = ".bedrock-instalado" // version que quedo instalada entera

// Pure indica si es el servidor oficial de Bedrock, sin Java.
func (v Snapshot) Pure() bool { return v.Provider == provider.BedrockID }

func (s *Server) pure() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile.Provider == provider.BedrockID
}

// BedrockGamemodes: el servidor de Bedrock no admite empezar como espectador.
var BedrockGamemodes = Gamemodes[:3]

// FreeBedrockPort es como FreePort, para el servidor de Bedrock, que usa TCP y UDP.
func (a *App) FreeBedrockPort() int {
	used := a.usedPorts(nil)
	port := DefaultBedrockPort
	for used[port] || lan.PortBusy(port) || lan.UDPBusy(port) {
		port++
	}
	return port
}

// FreePort busca otro puerto del tipo que necesita este servidor.
func (s *Server) FreePort() int {
	if s.pure() {
		return s.app.FreeBedrockPort()
	}
	return s.app.FreePort()
}

func (s Settings) bedrockProperties() map[string]string {
	return map[string]string{
		"server-name": strings.ReplaceAll(s.Name, ";", ","), // lo prohibe Bedrock
		"server-port": strconv.Itoa(s.Port),
		"gamemode":    s.Gamemode,
		"difficulty":  s.Difficulty,
		"max-players": strconv.Itoa(s.MaxPlayers),
		"level-seed":  s.Seed,
		"online-mode": "true",
		"allow-list":  strconv.FormatBool(s.Whitelist || s.Remote),
	}
}

func (s *Server) writeBedrockProperties(set Settings) error {
	path := filepath.Join(s.dir, "server.properties")
	old, err := config.ReadProperties(path)
	if err != nil {
		return err
	}
	props := set.bedrockProperties()
	if old["level-name"] == "" {
		props["level-name"] = "world"
	}
	return config.UpdateRawProperties(path, props)
}

func bedrockProgram() string {
	if runtime.GOOS == "windows" {
		return "bedrock_server.exe"
	}
	return "bedrock_server"
}

// prepareBDS instala el servidor o lo pone al dia, y devuelve el programa. Los celulares
// se actualizan solos y no entran a un servidor viejo, asi que se revisa en cada inicio.
func (s *Server) prepareBDS(ctx context.Context) (string, error) {
	if why := provider.BedrockSystem(); why != "" {
		return "", errors.New(why)
	}
	if err := bedrockNeeds(); err != nil {
		return "", err
	}
	program := filepath.Join(s.dir, bedrockProgram())
	mark := filepath.Join(s.dir, bedrockMark)
	b, _ := os.ReadFile(mark)
	installed := strings.TrimSpace(string(b))
	if _, err := os.Stat(program); err != nil {
		installed = ""
	}

	s.say(idioma.T("Revisando la versión de Bedrock"))
	prov, err := provider.Get(provider.BedrockID)
	if err != nil {
		return "", err
	}
	archive, latest := "", ""
	look, cancel := context.WithTimeout(ctx, 20*time.Second)
	all, err := prov.Versions(look, false)
	cancel()
	if err == nil {
		latest = provider.Latest(all)
		if latest != installed {
			archive, err = s.fetchBDS(ctx, prov, latest)
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		if installed == "" {
			return "", err
		}
		return program, s.identity() // sin internet sirve la que ya esta
	}
	if archive != "" {
		if s.HasWorld() {
			s.say(idioma.T("Copiando el mundo antes de actualizar"))
			if _, err := s.backupWorld(ctx, idioma.T("antes de actualizar a Bedrock ")+latest); err != nil {
				return "", fmt.Errorf(idioma.T("no se actualizó porque falló la copia del mundo: %w"), err)
			}
		}
		s.say(idioma.T("Instalando Bedrock ") + latest)
		if err := os.Remove(mark); err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err := s.installBDS(ctx, archive); err != nil {
			return "", err
		}
		s.mu.Lock()
		p := s.profile
		s.mu.Unlock()
		p.Version = latest
		if err := s.saveProfile(p); err != nil {
			return "", err
		}
		if err := config.WriteAtomic(mark, []byte(latest+"\n")); err != nil {
			return "", err
		}
	}
	return program, s.identity()
}

// fetchBDS guarda un solo .zip para todos los servidores.
func (s *Server) fetchBDS(ctx context.Context, prov provider.Provider, version string) (string, error) {
	dir := filepath.Join(s.app.dataDir, "bedrock")
	name := "bedrock-server-" + version + ".zip"
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return path, nil // solo se guarda completo
	}
	build, err := prov.Resolve(ctx, version)
	if err != nil {
		return "", err
	}
	if err := download.Fetch(ctx, build.Jar, path, s.progress); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "bedrock-server-*.zip"))
	for _, x := range old {
		if x != path {
			os.Remove(x) // si otro servidor lo esta usando, se queda
		}
	}
	return path, nil
}

// installBDS descomprime el programa sin tocar el mundo ni lo que haya elegido el usuario.
func (s *Server) installBDS(ctx context.Context, archive string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		os.Remove(archive) // se vuelve a bajar
		return errors.New(idioma.T("la descarga de Bedrock está dañada; inténtalo otra vez"))
	}
	defer z.Close()
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	props := filepath.Join(s.dir, "server.properties")
	mine, err := config.ReadProperties(props)
	if err != nil {
		return err
	}
	for _, f := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(name) || strings.HasPrefix(f.Name, "worlds/") {
			return errors.New(idioma.T("la descarga de Bedrock trae archivos que no se esperaban"))
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if name == "allowlist.json" || name == "permissions.json" {
			if _, err := root.Lstat(name); err == nil {
				continue
			}
		}
		if err := unzipTo(root, f, name); err != nil {
			return fmt.Errorf(idioma.T("no se pudo instalar Bedrock: %w"), err)
		}
	}
	return config.UpdateRawProperties(props, mine)
}

func unzipTo(root *os.Root, f *zip.File, name string) error {
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if name == bedrockProgram() {
		mode = 0o755
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil { // comprueba tambien el CRC
		out.Close()
		return err
	}
	return out.Close()
}

// identity guarda la clave del servidor. Sin ella cambiaria en cada inicio y los
// celulares volverian a preguntar si confian en el.
func (s *Server) identity() error {
	path := filepath.Join(s.dir, "keys", "server_identity_key.pem")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600)
}

// openHome pone al portero en el puerto de siempre y manda al servidor detras: es la unica
// forma de saber a quien rechaza, porque no lo dice.
func (s *Server) openHome(set Settings) error {
	used := s.app.usedPorts(s)
	s.mu.Lock()
	inner := s.profile.Inner
	s.mu.Unlock()
	// Uno distinto cada vez: el sistema tarda un minuto en soltar el anterior, y BDS no espera.
	for range innerPorts {
		if inner++; inner <= innerFirst || inner >= innerFirst+innerPorts {
			inner = innerFirst + 1
		}
		if !used[inner] && inner != set.Port && !lan.PortBusy(inner) {
			break
		}
	}
	knock := func(name, xuid string) { go s.bedrockKnock(name, xuid, false) }
	s.mu.Lock()
	home, wifi, door := s.home, s.wifi, s.door // al despertar siguen ahi
	s.mu.Unlock()
	if door != nil {
		door.SetTo(inner)
	}
	if home != nil {
		home.SetTo(inner)
	} else {
		var err error
		if home, err = doorman.Open(doorman.Options{Home: true, Port: set.Port, To: inner, Knock: knock, Glance: s.glance, Rouse: s.rouse}); err != nil {
			return &PortBusyError{set.Port}
		}
	}
	if wifi == nil && doorman.CanWifi {
		wifi, _ = doorman.OpenWifi(wifiPort, knock) // si ya lo usa otro servidor, este entra solo con su direccion
	}
	s.mu.Lock()
	s.home, s.wifi, s.inner = home, wifi, inner // los cierra finish
	p := s.profile
	s.mu.Unlock()
	p.Port, p.Inner = set.Port, inner
	if err := s.saveProfile(p); err != nil {
		return err
	}
	return config.UpdateRawProperties(filepath.Join(s.dir, "server.properties"), map[string]string{
		"server-port":      strconv.Itoa(inner),
		"server-udp-ports": strconv.Itoa(set.Port), // la partida sigue por el de siempre, que es el que abre el firewall
	})
}

const innerFirst, innerPorts = 24799, 200

var wifiPort = doorman.WifiPort // las pruebas usan otro

func (s *Server) bedrockCommand(program string) *exec.Cmd {
	cmd := exec.Command(program)
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+s.dir)
	return cmd
}

var bedrockPresentRE = regexp.MustCompile(`^\[[^\]]*INFO\] Player (connected|disconnected): (.+?), xuid: `)

// bedrockLine interpreta una linea del servidor de Bedrock. Con s.mu tomado.
func (s *Server) bedrockLine(plain string, set Settings) (changed bool) {
	_, text, _ := strings.Cut(plain, "] ")
	switch {
	case s.state != Starting:
	case strings.HasPrefix(text, "Accepting clients on "):
		s.accepting = true
	case text == "Server started." && !s.accepting:
		// Con el puerto ocupado dice que inicio, pero nadie podria entrar.
		s.noPort = true
		io.WriteString(s.stdin, "stop\n")
	case text == "Server started.":
		s.state, s.message, changed = Running, "", true
		fmt.Fprintf(s.stdin, "gamerule pvp %t\n", set.PvP)
	}
	if m := bedrockPresentRE.FindStringSubmatch(plain); m != nil {
		s.players = slices.DeleteFunc(s.players, func(p string) bool { return p == m[2] })
		if m[1] == "connected" {
			s.players = append(s.players, m[2])
		}
		changed = true
	}
	return changed
}

// CheckPlayer comprueba un nombre segun el tipo de servidor.
func (s *Server) CheckPlayer(name string) error {
	if s.pure() {
		return checkGamertag(name)
	}
	return CheckPlayerName(name)
}

// checkGamertag evita que un nombre de Xbox, que admite espacios, inyecte otra cosa.
func checkGamertag(name string) error {
	bad := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" _-#", r)
	}
	if n := len([]rune(name)); n == 0 || n > 20 || strings.TrimSpace(name) != name || strings.ContainsFunc(name, bad) {
		return fmt.Errorf(idioma.T("%q no es un nombre de Xbox válido"), name)
	}
	return nil
}

func (s *Server) bedrockPlayer(a PlayerAction, name string) error {
	if err := checkGamertag(name); err != nil {
		return err
	}
	command := string(a)
	switch a {
	case WhitelistAdd:
		command = "allowlist add"
	case WhitelistRemove:
		command = "allowlist remove"
	case Ban: // Bedrock no tiene bloqueos: basta con que no este en la lista
		return s.block(name)
	case Pardon:
		return nil
	default:
		if !slices.Contains(s.Snapshot().Players, name) {
			return errors.New(name + idioma.T(" tiene que estar jugando en este momento"))
		}
	}
	return s.Command(command + ` "` + name + `"`)
}

// bedrockFiles pide al servidor que prepare el mundo y dice que copiar de cada archivo.
// Despues hay que mandar "save resume".
func (s *Server) bedrockFiles(ctx context.Context) ([]backup.File, error) {
	w, err := s.worldDir()
	if err != nil {
		return nil, err
	}
	lines := make(chan string, 64)
	defer s.app.Subscribe(func(e Event) {
		if e.Kind == EventLog && e.Server == s {
			select {
			case lines <- logline.Clean(e.Line):
			default:
			}
		}
	})()
	if err := s.Command("save hold"); err != nil {
		return nil, err
	}
	ask := time.NewTicker(time.Second)
	defer ask.Stop()
	limit := time.After(saveTimeout)
	ready := false
	for {
		select {
		case l := <-lines:
			if ready {
				return parseBedrockFiles(filepath.Dir(w), filepath.Base(w), l)
			}
			ready = strings.Contains(l, "Files are now ready to be copied")
		case <-ask.C:
			if ready {
				continue
			}
			if err := s.Command("save query"); err != nil {
				return nil, err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-limit:
			return nil, errors.New(idioma.T("el servidor no respondió al guardar; inténtalo otra vez"))
		}
	}
}

// parseBedrockFiles lee "world/level.dat:3049, world/db/000003.log:575". El servidor sigue
// escribiendo: solo vale el principio de cada archivo, hasta ese tamaño.
func parseBedrockFiles(base, level, line string) ([]backup.File, error) {
	var out []backup.File
	for _, x := range strings.Split(line, ", ") {
		i := strings.LastIndexByte(x, ':')
		if i < 0 {
			return nil, errors.New(idioma.T("no se entendió la lista de archivos del mundo"))
		}
		size, err := strconv.ParseInt(x[i+1:], 10, 64)
		name := filepath.FromSlash(x[:i])
		if err != nil || size < 0 || !filepath.IsLocal(name) || !strings.HasPrefix(x[:i], level+"/") {
			return nil, errors.New(idioma.T("no se entendió la lista de archivos del mundo"))
		}
		out = append(out, backup.File{Path: filepath.Join(base, name), Name: x[:i], Size: size})
	}
	return out, nil
}
