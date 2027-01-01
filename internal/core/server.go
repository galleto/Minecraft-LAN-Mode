package core

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/doorman"
	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/java"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

type State int

const (
	Stopped  State = iota
	Working        // descargando o haciendo una copia
	Starting       // cargando el mundo
	Running
	Stopping
	Sleeping // apagado, pero alguien que quiera entrar lo enciende
)

func (s State) String() string {
	return [...]string{idioma.T("Apagado"), idioma.T("Preparando"), idioma.T("Iniciando"), idioma.T("En línea"), idioma.T("Deteniendo"), idioma.T("Durmiendo")}[s]
}

const (
	profileFile = "lanmode.json"
	jarFile     = "server.jar"
	launchFile  = "arranque.json" // en vez de server.jar, para los que se instalan
	maxLog      = 2000
)

// profile es lo que no cabe en server.properties.
type profile struct {
	Name      string `json:"name"`
	Provider  string `json:"provider"`
	Version   string `json:"version"`
	JavaMajor int    `json:"javaMajor,omitempty"` // permite iniciar sin internet
	Firewall  int    `json:"firewall,omitempty"`  // puerto que ya se abrio desde la app
	RAMMB     int    `json:"ramMB"`
	PvP       bool   `json:"pvp"`
	Sleep     int    `json:"sleep,omitempty"` // minutos sin nadie para dormirse; 0 es nunca

	Bedrock         bool `json:"bedrock,omitempty"`
	BedrockPort     int  `json:"bedrockPort,omitempty"`
	BedrockFirewall int  `json:"bedrockFirewall,omitempty"` // como Firewall
	Remote          bool `json:"remote,omitempty"`          // tambien entran desde otras casas

	Addons  []installedAddon `json:"addons,omitempty"`  // los que se bajaron de Modrinth
	Pending []Wanted         `json:"pending,omitempty"` // elegidos al crear: se bajan al iniciar
	Pack    *Wanted          `json:"pack,omitempty"`    // modpack que falta instalar

	Keys map[string]string `json:"keys,omitempty"` // direcciones personales de la v1.3.0-beta: siguen sirviendo
	// Java no premium: las casas desde las que se acepto a cada amigo. No sale de este equipo.
	Homes   map[string][]netip.Prefix `json:"homes,omitempty"`
	Blocked []string                  `json:"blocked,omitempty"` // no vuelven a avisar
	FarPort int                       `json:"farPort,omitempty"` // donde atiende el portero
	FarStay bool                      `json:"farStay,omitempty"` // la entrada no se cierra a las 12 horas

	Port  int `json:"port,omitempty"`  // solo Bedrock: el que usan los jugadores…
	Inner int `json:"inner,omitempty"` // …mientras server.properties lleva este, detras del portero

	FromPack *Wanted `json:"fromPack,omitempty"` // modpack ya instalado: los amigos necesitan el mismo
}

// Snapshot es una foto del servidor para mostrarla en pantalla.
type Snapshot struct {
	ID, Name, Provider, Version, Dir string

	State   State
	Message string // que esta haciendo, o el resultado de lo ultimo
	Err     error  // por que fallo la ultima operacion
	Done    int64  // bytes descargados
	Total   int64  // 0 si no hay descarga; -1 si no se conoce
	Port    int
	Bedrock int // puerto para los de Bedrock; 0 si no pueden entrar
	Players []string
	Saving  bool // copiando el mundo con el servidor en linea

	Remote     bool   // servidor a distancia
	FarBusy    bool   // abriendo la entrada
	FarAddress string // para los de fuera; vacia si la entrada esta cerrada
	FarPort    int
	FarStay    bool      // se queda hasta apagar
	FarUntil   time.Time // cuando se cierra, si no se queda
	FarSoon    bool      // falta poco

	Fell time.Time // ultima caida de la que se recupero; cero si no hubo

	Knocks []Knock // intentaron entrar sin estar en la lista
}

// PortBusyError indica que otro programa usa el puerto.
type PortBusyError struct{ Port int }

func (e *PortBusyError) Error() string {
	return fmt.Sprintf(idioma.T("el puerto %d ya lo usa otro programa u otro servidor"), e.Port)
}

type Server struct {
	app     *App
	id, dir string

	mu        sync.Mutex
	profile   profile
	state     State
	message   string
	err       error
	done      int64
	total     int64
	port      int
	bedrock   int // puerto de Bedrock en uso, o 0
	players   []string
	log       []string
	logEnd    int                // lineas emitidas en total, incluidas las ya descartadas
	cancel    context.CancelFunc // cancela la preparacion
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	java      string             // programa en marcha, para el firewall
	quiet     context.CancelFunc // deja de anunciar el servidor en la red
	saving    context.CancelFunc // cancela la copia en linea; nil si no hay
	far       farEntry           // entrada desde internet; nil si no hay
	farStop   context.CancelFunc // cancela la apertura; nil si no hay entrada
	farGone   chan struct{}      // se cierra cuando la ultima entrada termino de cerrarse
	farBusy   bool
	farUntil  time.Time
	farTimer  *time.Timer
	falls     []time.Time      // caidas recientes
	door      *doorman.Doorman // atiende a los de fuera; nil si no hay entrada
	home      *doorman.Doorman // Bedrock: atiende a los de la casa
	wifi      *doorman.Wifi    // Bedrock: atiende a quien lo encuentra solo en la red; nil si no se puede
	inner     int              // Bedrock: puerto del servidor, detras del portero
	offline   bool             // el servidor en marcha admite cuentas no premium
	knocks    []Knock
	lastID    playerEntry        // ultimo jugador que el servidor identifico
	accepting bool               // Bedrock: ya escucha en su puerto
	noPort    bool               // otro programa gano el puerto mientras arrancaba
	crashed   bool               // el registro menciona un informe de fallo
	nap       *time.Timer        // cuenta el tiempo sin jugadores
	release   func()             // deja que la PC se suspenda; nil si no se le impide
	fresh     bool               // el mundo se acaba de crear
	dozing    bool               // se esta apagando para dormir
	guards    []*doorman.Doorman // dormido: atienden en los puertos del servidor
	look      []byte             // lo que ven los de Bedrock mientras duerme
	rising    context.Context    // de la ultima vez que desperto; nil si no ha dormido

	finished chan struct{} // se cierra al volver a Stopped
}

var announce = lan.Announce // las pruebas lo sustituyen

func newServer(a *App, id, dir string, p profile) *Server {
	idle := make(chan struct{})
	close(idle)
	return &Server{app: a, id: id, dir: dir, profile: p, finished: idle}
}

func (s *Server) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	var fell time.Time
	if n := len(s.falls); n > 0 && s.state != Stopped {
		fell = s.falls[n-1]
	}
	left := time.Until(s.farUntil)
	return Snapshot{
		ID: s.id, Name: s.profile.Name, Provider: s.profile.Provider, Version: s.profile.Version, Dir: s.dir,
		State: s.state, Message: s.message, Err: s.err, Done: s.done, Total: s.total,
		Port: s.port, Bedrock: s.bedrock, Players: slices.Clone(s.players), Saving: s.saving != nil,
		Remote: s.profile.Remote, FarBusy: s.farBusy, FarAddress: s.farAddress(), FarPort: s.profile.FarPort,
		FarStay: s.profile.FarStay, FarUntil: s.farUntil, FarSoon: s.far != nil && !s.profile.FarStay && left > 0 && left <= farWarn, Fell: fell,
		Knocks: slices.Clone(s.knocks),
	}
}

func (s *Server) Settings() (Settings, error) {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	return readSettings(s.dir, p)
}

// LogSince devuelve las lineas de consola posteriores a from y el valor que hay
// que pasar la proxima vez. Con from = 0 devuelve todas las guardadas.
func (s *Server) LogSince(from int) (lines []string, next int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := s.logEnd - len(s.log)
	return slices.Clone(s.log[min(max(from-start, 0), len(s.log)):]), s.logEnd
}

func (s *Server) idle() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finished
}

func (s *Server) changed() { s.app.emit(Event{Kind: EventChanged, Server: s}) }

// begin reserva el servidor para una tarea; finish lo libera.
func (s *Server) begin(message string) (context.Context, error) {
	s.mu.Lock()
	if s.state != Stopped {
		s.mu.Unlock()
		return nil, errors.New(idioma.T("primero detén el servidor o espera a que termine"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.state, s.message, s.err, s.done, s.total = Working, message, nil, 0, 0
	s.cancel, s.finished = cancel, make(chan struct{})
	s.mu.Unlock()
	s.changed()
	return ctx, nil
}

func (s *Server) finish(message string, err error) {
	s.mu.Lock()
	if errors.Is(err, context.Canceled) {
		message, err = idioma.T("Cancelado"), nil
	}
	s.cancel()
	s.hush()
	home, wifi, guards := s.home, s.wifi, s.guards
	s.home, s.wifi, s.inner, s.guards, s.dozing = nil, nil, 0, nil, false
	s.mu.Unlock()
	for _, d := range guards {
		d.Close()
	}
	if home != nil {
		home.Close()
	}
	if wifi != nil {
		wifi.Close()
	}
	s.mu.Lock()
	s.state, s.message, s.err, s.done, s.total = Stopped, message, err, 0, 0
	s.players, s.cmd, s.stdin, s.knocks, s.look, s.rising = nil, nil, nil, nil, nil, nil
	s.tend()
	close(s.finished)
	s.mu.Unlock()
	s.changed()
}

// hush deja de anunciar el servidor, cierra la entrada desde internet y cancela la copia en linea. Con s.mu tomado.
func (s *Server) hush() {
	if s.quiet != nil {
		s.quiet()
		s.quiet = nil
	}
	if s.saving != nil {
		s.saving()
	}
	go s.dropFar()()
}

func (s *Server) progress(label string, done, total int64) {
	s.mu.Lock()
	s.message, s.done, s.total = idioma.T("Descargando ")+label, done, total
	s.mu.Unlock()
	s.changed()
}

// Start descarga lo que falte e inicia el servidor en segundo plano.
func (s *Server) Start() error {
	set, err := s.Settings()
	if err != nil {
		return err
	}
	if !config.EULAAccepted(s.dir) {
		return errors.New(idioma.T("falta aceptar la EULA de Minecraft: ") + config.EULAURL)
	}
	if s.Snapshot().State == Sleeping {
		return s.Wake()
	}
	pure := s.pure()
	if set.Remote { // por si se apago la lista editando el archivo
		if err := s.write(set); err != nil {
			return err
		}
	}
	if s.Snapshot().State == Stopped && (lan.PortBusy(set.Port) || pure && lan.UDPBusy(set.Port)) {
		return &PortBusyError{set.Port}
	}
	ctx, err := s.begin(idioma.T("Preparando"))
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.falls = nil
	s.mu.Unlock()
	go s.boot(ctx, set)
	return nil
}

func (s *Server) boot(ctx context.Context, set Settings) {
	prepare := s.prepare
	if s.pure() {
		prepare = s.prepareBDS
	}
	program, err := prepare(ctx)
	if err == nil && set.Bedrock {
		set.BedrockPort, err = s.prepareBedrock(ctx, set)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = s.launch(program, set)
	}
	if err != nil {
		s.finish("", err)
	}
}

// prepare deja listos server.jar y Java, y devuelve la ruta de Java.
func (s *Server) prepare(ctx context.Context) (string, error) {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	jar := s.programFile(p.Provider)
	_, err := os.Stat(jar)
	if fix, ok := provider.LogFix(p.Version); ok && p.Provider == "vanilla" && err == nil {
		_, err = os.Stat(filepath.Join(s.dir, fix.Path)) // sin el arreglo de seguridad no se inicia
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err != nil || p.JavaMajor == 0 {
		prov, perr := provider.Get(p.Provider)
		if perr != nil {
			return "", perr
		}
		build, rerr := provider.ResolveFor(ctx, prov, p.Version, p.packLoader(p.Provider, p.Version))
		if rerr != nil {
			return "", rerr
		}
		if err != nil {
			if err := s.fetch(ctx, build, jar); err != nil {
				return "", err
			}
		}
		s.mu.Lock()
		p = s.profile
		s.mu.Unlock()
		p.JavaMajor = build.JavaMajor
		if err := s.saveProfile(p); err != nil {
			return "", err
		}
	}
	program, err := java.Ensure(ctx, s.app.javaDir(), p.JavaMajor, s.progress)
	if err != nil {
		return "", err
	}
	if err := s.installPending(ctx); err != nil {
		return "", err
	}
	return program, s.checkGaps()
}

// packLoader es el cargador que pide el modpack, si el servidor sigue siendo el suyo.
func (p profile) packLoader(serverType, version string) string {
	if w := cmp.Or(p.Pack, p.FromPack); w != nil && p.Provider == serverType && p.Version == version {
		return w.Loader
	}
	return ""
}

// programFile es lo que se inicia: el .jar o, si hubo que instalarlo, sus opciones.
func (s *Server) programFile(serverType string) string {
	switch serverType {
	case "forge", "neoforge", "quilt":
		return filepath.Join(s.dir, launchFile)
	}
	return filepath.Join(s.dir, jarFile)
}

// fetch deja el programa del servidor en jar, ya completo.
func (s *Server) fetch(ctx context.Context, b provider.Build, jar string) error {
	for _, e := range b.Extra {
		path := filepath.Join(s.dir, filepath.FromSlash(e.Path))
		if _, err := os.Stat(path); err == nil {
			continue // solo se guarda despues de verificarlo
		}
		if err := download.Fetch(ctx, e.File, path, s.progress); err != nil {
			return err
		}
	}
	tmp := jar + ".tmp"
	defer os.Remove(tmp)
	if err := download.Fetch(ctx, b.Jar, tmp, s.progress); err != nil {
		return err
	}
	if len(b.Install) > 0 {
		return s.runInstaller(ctx, b, tmp, jar)
	}
	if b.Finish != nil {
		if err := b.Finish(tmp); err != nil {
			return err
		}
	}
	return os.Rename(tmp, jar)
}

// Change cambia el tipo de servidor o la version en segundo plano. Primero descarga todo y copia
// el mundo; si algo de eso falla, el servidor se queda como estaba.
// Con el mismo tipo y version, baja la compilacion mas reciente.
func (s *Server) Change(prov provider.Provider, version string) error {
	ctx, err := s.begin(idioma.T("Preparando ") + prov.Name() + " " + version)
	if err != nil {
		return err
	}
	go func() { s.finish(s.change(ctx, prov, version)) }()
	return nil
}

func (s *Server) change(ctx context.Context, prov provider.Provider, version string) (message string, err error) {
	if s.pure() != (prov.ID() == provider.BedrockID) {
		return "", errors.New(idioma.T("los mundos de Java y de Bedrock son distintos: crea otro servidor"))
	}
	set, err := s.Settings()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	build, err := provider.ResolveFor(ctx, prov, version, p.packLoader(prov.ID(), version))
	if err != nil {
		return "", err
	}
	jar := s.programFile(prov.ID())
	next := jar + ".new"
	defer os.Remove(next)
	if err := s.fetch(ctx, build, next); err != nil {
		return "", err
	}
	if _, err := java.Ensure(ctx, s.app.javaDir(), build.JavaMajor, s.progress); err != nil {
		return "", err
	}
	message = idioma.T("Ahora usa ") + prov.Name() + " " + version + "."
	if s.HasWorld() {
		s.say(idioma.T("Copiando el mundo"))
		path, err := s.backupWorld(ctx, idioma.T("antes de cambiar a ")+prov.Name()+" "+version)
		if err != nil {
			return "", fmt.Errorf(idioma.T("no se cambió la versión porque falló la copia del mundo: %w"), err)
		}
		message += idioma.T(" Copia del mundo: ") + path
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Sin server.jar, Start descarga el que diga el perfil: un corte en mitad de
	// estos pasos nunca deja una version guardada con el programa de otra.
	if err := s.removeProgram(); err != nil {
		return "", err
	}
	if !splitsWorld(prov.ID()) {
		if err := s.joinDims(); err != nil {
			return "", fmt.Errorf(idioma.T("no se pudo ordenar el mundo: %w"), err)
		}
	}
	if p.Provider != prov.ID() {
		p.FromPack = nil
	}
	p.Provider, p.Version, p.JavaMajor = prov.ID(), version, build.JavaMajor
	if p.Bedrock && bedrockProblem(ctx, p.Provider, p.Version) != "" {
		if err := s.parkBedrock(true); err != nil {
			return "", err
		}
		p.Bedrock, set.Bedrock = false, false
	}
	if err := s.saveProfile(p); err != nil {
		return "", err
	}
	if err := os.Rename(next, jar); err != nil {
		return "", err
	}
	return message, s.write(set)
}

func (s *Server) say(message string) {
	s.mu.Lock()
	s.message, s.done, s.total = message, 0, 0
	s.mu.Unlock()
	s.changed()
}

func (s *Server) saveProfile(p profile) error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := config.WriteAtomic(filepath.Join(s.dir, profileFile), append(b, '\n')); err != nil {
		return err
	}
	s.mu.Lock()
	s.profile = p
	s.mu.Unlock()
	return nil
}

func (s *Server) javaMajor() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile.JavaMajor
}

// memoryArgs: sin actividad, Java devuelve memoria al equipo; y desde la 25 cada objeto ocupa
// menos. Esto ultimo no se usa con mods: alguno podria depender del tamaño de antes.
func memoryArgs(kind string, major int) (args []string) {
	if major >= 17 {
		args = append(args, "-XX:G1PeriodicGCInterval=60000")
	}
	if major >= 25 && slices.Contains([]string{"vanilla", "paper", "purpur"}, kind) {
		args = append(args, "-XX:+UseCompactObjectHeaders")
	}
	return args
}

func (s *Server) launch(program string, set Settings) error {
	pure := s.pure()
	if pure {
		if err := s.openHome(set); err != nil {
			return err
		}
	}
	fresh := !pure && !s.HasWorld()
	v := s.Snapshot()
	args := []string{fmt.Sprintf("-Xmx%dM", set.RAMMB),
		"-Dfile.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8", "-Dstdin.encoding=UTF-8"}
	// Por IPv6 se podria llegar desde internet sin pasar por el portero. A Geyser no le afecta: el juego de
	// Bedrock va por una libreria aparte.
	if set.Remote || set.NonPremium && !set.Bedrock {
		args = append(args, "-Djava.net.preferIPv4Stack=true")
	}
	if provider.IsOld(v.Version) {
		args = append(args, "-Dlog4j2.formatMsgNoLookups=true")
		if fix, ok := provider.LogFix(v.Version); ok && v.Provider == "vanilla" {
			args = append(args, "-Dlog4j.configurationFile="+fix.Path)
		}
	}
	if !pure {
		args = append(args, memoryArgs(v.Provider, s.javaMajor())...)
		more, err := s.launchArgs(v.Provider)
		if err != nil {
			return err
		}
		args = append(args, more...)
	}
	cmd := exec.Command(program, append(args, "nogui")...)
	if pure {
		cmd = s.bedrockCommand(program)
	}
	cmd.Dir = s.dir
	isolate(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw

	s.mu.Lock()
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		return fmt.Errorf(idioma.T("no se pudo iniciar el servidor: %w"), err)
	}
	if s.rising == nil { // al volver de dormir o de una caida, lo anterior sirve para saber que paso
		s.log = nil
	}
	s.cmd, s.stdin, s.port, s.crashed, s.noPort, s.accepting, s.java = cmd, stdin, set.Port, false, false, false, program
	s.bedrock, s.offline, s.lastID, s.fresh = 0, set.NonPremium, playerEntry{}, fresh
	if set.Bedrock {
		s.bedrock = set.BedrockPort
	}
	if pure {
		s.bedrock = set.Port
		if me, err := os.Executable(); err == nil {
			s.java = me // quien escucha es la app
		}
		if pid := cmd.Process.Pid; s.wifi != nil {
			s.wifi.Find(func() int { return doorman.UDPPort(pid, set.Port) })
		}
	}
	s.state, s.message, s.done, s.total = Starting, idioma.T("Cargando el mundo"), 0, 0
	if _, err := os.Stat(filepath.Join(s.dir, "libraries")); err != nil && !pure {
		s.message = idioma.T("Preparando el servidor; la primera vez tarda más")
	}
	s.mu.Unlock()
	s.changed()

	read := make(chan struct{})
	go func() {
		defer close(read)
		// ReadString no limita la longitud: una linea enorme no bloquea a Java.
		r := bufio.NewReader(pr)
		for {
			line, err := r.ReadString('\n')
			if line = strings.TrimRight(line, "\r\n"); line != "" {
				s.addLine(line, set)
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		pw.Close()
		<-read
		s.mu.Lock()
		// Minecraft puede salir con codigo 0 aunque se haya caido: tambien cuenta
		// como error cerrarse sin terminar de iniciar o dejar un informe de fallo.
		failed := s.state != Stopping && (err != nil || s.state == Starting || s.crashed)
		again := failed && s.revive()
		s.mu.Unlock()
		if again {
			s.changed()
			s.rest(set)
			s.Wake()
			return
		}
		if failed && s.noPort {
			s.finish("", &PortBusyError{set.Port})
			return
		}
		if failed {
			s.finish("", errors.New(idioma.T("el servidor se cerró por un error; mira las últimas líneas de la consola")))
			return
		}
		s.mu.Lock()
		dozing := s.dozing
		s.mu.Unlock()
		if dozing {
			s.rest(set)
			return
		}
		s.finish("", nil)
	}()
	return nil
}

// Los formatos cambian segun version y tipo: "[hora] [hilo/INFO]: ", "[hora INFO]: ",
// en Forge "[hora] [hilo/INFO] [clase]: "
// y, en versiones recientes, "System chat: " delante del aviso. El prefijo
// obligatorio evita confundirlos con el chat, que lleva <nombre>.
var (
	logPrefix = `^\[[^\]]*\](?: \[[^\]]*\]){0,2}: `
	doneRE    = regexp.MustCompile(logPrefix + `Done \(`)
	crashRE   = regexp.MustCompile(logPrefix + `This crash report has been saved to`)
	presentRE = regexp.MustCompile(logPrefix + `(?:System chat: )?(\.?[A-Za-z0-9_]{1,16}) (joined|left) the game$`)
)

func (s *Server) addLine(line string, set Settings) {
	plain := logline.Clean(line) // Paper colorea algunos avisos
	s.mu.Lock()
	s.log = append(s.log, line)
	s.logEnd++
	if len(s.log) > maxLog+500 {
		s.log = slices.Clone(s.log[len(s.log)-maxLog:])
	}
	if s.profile.Provider == provider.BedrockID {
		changed := s.bedrockLine(plain, set)
		if changed {
			s.tend()
		}
		s.mu.Unlock()
		s.app.emit(Event{Kind: EventLog, Server: s, Line: line})
		if changed {
			s.changed()
		}
		return
	}
	changed := false
	if s.state == Starting && doneRE.MatchString(plain) {
		s.state, s.message, changed = Running, "", true
		if s.fresh { // Minecraft tarda minutos en guardarlo entero; si se cortara antes, no volveria a abrir
			io.WriteString(s.stdin, "save-all\n")
		}
		if pvpIsGamerule(s.profile.Version) {
			for _, in := range pvpPlaces(s.profile.Provider) {
				fmt.Fprintf(s.stdin, "%sgamerule pvp %t\n", in, set.PvP)
			}
		}
		if s.quiet != nil { // al despertar, el anuncio de antes sigue
			s.quiet()
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.quiet = cancel
		go announce(ctx, set.Name, set.Port)
	}
	if s.state == Starting && strings.Contains(plain, "FAILED TO BIND TO PORT") {
		s.noPort = true
	}
	changed = s.watchDoor(plain) || changed
	if crashRE.MatchString(plain) {
		s.crashed = true
	}
	if m := presentRE.FindStringSubmatch(plain); m != nil {
		s.players = slices.DeleteFunc(s.players, func(p string) bool { return p == m[1] })
		if m[2] == "joined" {
			s.players = append(s.players, m[1])
		}
		changed = true
	}
	if changed {
		s.tend()
	}
	s.mu.Unlock()
	s.app.emit(Event{Kind: EventLog, Server: s, Line: line})
	if changed {
		s.changed()
	}
}

// pvpPlaces: Paper guarda esta regla por separado en cada dimension.
func pvpPlaces(provider string) []string {
	if !splitsWorld(provider) {
		return []string{""}
	}
	return []string{"execute in minecraft:overworld run ", "execute in minecraft:the_nether run ", "execute in minecraft:the_end run "}
}

// Stop cancela la preparacion o apaga el servidor guardando el mundo.
func (s *Server) Stop() error {
	s.mu.Lock()
	var err error
	switch s.state {
	case Working:
		s.cancel()
	case Starting, Running:
		s.hush()
		s.state, s.message = Stopping, idioma.T("Guardando el mundo")
		_, err = io.WriteString(s.stdin, "stop\n")
		s.tend()
	case Stopping: // se iba a dormir: que se apague del todo
		s.dozing = false
		s.hush()
	case Sleeping:
		s.mu.Unlock()
		s.finish("", nil)
		return nil
	case Stopped:
		err = errors.New(idioma.T("el servidor ya está apagado"))
	}
	s.mu.Unlock()
	s.changed()
	return err
}

// Kill cierra Java sin guardar. Es el ultimo recurso.
func (s *Server) Kill() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		return errors.New(idioma.T("el servidor no está encendido"))
	}
	s.state, s.dozing = Stopping, false
	return s.cmd.Process.Kill()
}

// Command manda un comando a la consola del servidor.
func (s *Server) Command(c string) error {
	c = strings.TrimPrefix(strings.TrimSpace(c), "/")
	if c == "" || strings.ContainsFunc(c, isControl) {
		return errors.New(idioma.T("comando vacío o no válido"))
	}
	if c == "stop" {
		return s.Stop()
	}
	if f := strings.Fields(strings.ToLower(c)); len(f) > 1 && s.Snapshot().Remote {
		if name := strings.TrimPrefix(f[0], "minecraft:"); (name == "allowlist" || name == "whitelist") && f[1] == "off" {
			return errors.New(idioma.T(FarAdded))
		}
	}
	if s.pure() {
		return s.send(c)
	}
	// Escrito a mano en modo no premium, este comando guardaria mal el nombre.
	if f := strings.Fields(c); len(f) == 3 && f[0] == "whitelist" && (f[1] == "add" || f[1] == "remove") && f[2][0] != '.' {
		if set, err := s.Settings(); err == nil && set.NonPremium {
			return s.Player(PlayerAction(f[0]+" "+f[1]), f[2])
		}
	}
	return s.send(c)
}

func (s *Server) send(c string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != Running {
		return errors.New(idioma.T("el servidor tiene que estar en línea"))
	}
	s.tend() // quien escribe en la consola esta usando el servidor
	_, err := io.WriteString(s.stdin, c+"\n")
	return err
}

// SetWhitelist la activa o desactiva, con el servidor encendido o apagado.
func (s *Server) SetWhitelist(on bool) error {
	if !on && s.Snapshot().Remote {
		return errors.New(idioma.T(FarAdded))
	}
	if s.pure() && s.Snapshot().State == Running {
		set, err := s.Settings()
		if err != nil {
			return err
		}
		set.Whitelist = on // el comando no lo guarda para la proxima vez
		if err := s.write(set); err != nil {
			return err
		}
		return s.Command("allowlist " + map[bool]string{true: "on", false: "off"}[on])
	}
	if s.Snapshot().State == Running {
		return s.Command("whitelist " + map[bool]string{true: "on", false: "off"}[on])
	}
	set, err := s.Settings()
	if err != nil {
		return err
	}
	set.Whitelist = on
	_, err = s.UpdateSettings(set)
	return err
}

func (s *Server) worldDir() (string, error) {
	p, err := config.ReadProperties(filepath.Join(s.dir, "server.properties"))
	if err != nil {
		return "", err
	}
	level := p["level-name"]
	if level == "" {
		level = "world"
	}
	if !filepath.IsLocal(level) || filepath.Clean(level) == "." {
		return "", errors.New(idioma.T("level-name apunta fuera de la carpeta del servidor"))
	}
	if s.pure() {
		return filepath.Join(s.dir, "worlds", level), nil
	}
	return filepath.Join(s.dir, level), nil
}

// HasWorld indica si el mundo ya se genero.
func (s *Server) HasWorld() bool {
	w, err := s.worldDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(w, "level.dat"))
	return err == nil
}

// UpdateSettings guarda los ajustes con el servidor apagado. Cambiar entre premium
// y no premium cambia el identificador de los jugadores, que pueden perder su
// inventario: antes se copia el mundo y se devuelve la ruta de la copia.
func (s *Server) UpdateSettings(set Settings) (backupPath string, err error) {
	set.Name = strings.TrimSpace(set.Name)
	if err := set.Validate(); err != nil {
		return "", err
	}
	if v := s.Snapshot(); set.Bedrock {
		if why := BedrockReason(v.Provider, v.Version); why != "" {
			return "", errors.New(idioma.T("no pueden entrar jugadores de Bedrock: ") + why)
		}
	}
	ctx, err := s.begin(idioma.T("Guardando ajustes"))
	if err != nil {
		return "", err
	}
	defer s.finish("", nil) // el error se devuelve a quien llama

	old, err := s.Settings()
	if err != nil {
		return "", err
	}
	if s.HasWorld() {
		if set.Seed != old.Seed || set.WorldType != old.WorldType {
			return "", errors.New(idioma.T("la semilla y el tipo de mundo solo se pueden elegir antes de crear el mundo"))
		}
		reason := ""
		switch {
		case set.NonPremium != old.NonPremium:
			reason = idioma.T("antes de cambiar entre premium y no premium")
		case set.Bedrock && !old.Bedrock:
			reason = idioma.T("antes de dejar entrar a Bedrock")
		}
		if reason != "" {
			if backupPath, err = s.backupWorld(ctx, reason); err != nil {
				return "", fmt.Errorf(idioma.T("no se cambió nada porque falló la copia del mundo: %w"), err)
			}
		}
	}
	if set.Bedrock != old.Bedrock {
		if err := s.parkBedrock(!set.Bedrock); err != nil {
			return backupPath, err
		}
	}
	return backupPath, s.write(set)
}

func (s *Server) write(set Settings) error {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	var err error
	if p.Provider == provider.BedrockID {
		p.Port, p.Inner = 0, 0
		err = s.writeBedrockProperties(set)
	} else {
		err = config.UpdateProperties(filepath.Join(s.dir, "server.properties"), set.properties(p.Version))
	}
	if err != nil {
		return err
	}
	p.Name, p.RAMMB, p.PvP, p.Bedrock, p.BedrockPort, p.Remote, p.Sleep = set.Name, set.RAMMB, set.PvP, set.Bedrock, set.BedrockPort, set.Remote, set.Sleep
	return s.saveProfile(p)
}
