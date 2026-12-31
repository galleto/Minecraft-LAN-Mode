// Package core es la logica comun de la ventana y de la terminal.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

type EventKind int

const (
	EventChanged EventKind = iota // cambio el estado, el progreso o los jugadores
	EventLog                      // hay una linea nueva de consola
)

type Event struct {
	Kind   EventKind
	Server *Server
	Line   string
}

type App struct {
	dataDir string

	mu      sync.Mutex
	servers []*Server
	subs    map[int]func(Event)
	nextSub int

	// Importaciones en curso: al salir se cancelan y se espera a que limpien.
	importing int
	closing   context.Context
	close     context.CancelFunc
	imports   sync.WaitGroup
}

// DefaultDataDir es donde se guardan servidores, copias y Java.
func DefaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	// Hasta la v1.0.2 la app se llamaba Minecraft LAN Mode. Quien ya la usaba sigue con
	// su carpeta: mover los mundos no aporta nada y podria salir mal.
	old := filepath.Join(home, "MinecraftLANMode")
	if info, err := os.Stat(filepath.Join(old, "servers")); err == nil && info.IsDir() {
		return old, nil
	}
	return filepath.Join(home, "CraftEnCasa"), nil
}

// Open carga los servidores guardados. Los perfiles dañados no impiden abrir
// la app: se devuelven como avisos.
func Open(dataDir string) (*App, []error, error) {
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, nil, err
	}
	a := &App{dataDir: dataDir, subs: map[int]func(Event){}}
	a.closing, a.close = context.WithCancel(context.Background())
	if err := os.MkdirAll(a.serversDir(), 0o755); err != nil {
		return nil, nil, err
	}
	a.loadLanguage()
	entries, err := os.ReadDir(a.serversDir())
	if err != nil {
		return nil, nil, err
	}
	var warnings []error
	for _, e := range entries {
		dir := filepath.Join(a.serversDir(), e.Name())
		if strings.HasPrefix(e.Name(), trashPrefix) {
			continue // resto de un borrado que no pudo terminar
		}
		b, err := os.ReadFile(filepath.Join(dir, profileFile))
		if os.IsNotExist(err) {
			continue
		}
		var p profile
		if err == nil {
			err = json.Unmarshal(b, &p)
		}
		if err != nil {
			warnings = append(warnings, fmt.Errorf(idioma.T("no se pudo leer el servidor %q: %w"), e.Name(), err))
			continue
		}
		a.servers = append(a.servers, newServer(a, e.Name(), dir, p))
	}
	return a, warnings, nil
}

func (a *App) DataDir() string    { return a.dataDir }
func (a *App) serversDir() string { return filepath.Join(a.dataDir, "servers") }
func (a *App) javaDir() string    { return filepath.Join(a.dataDir, "java") }

func (a *App) Servers() []*Server {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.servers)
}

// Subscribe avisa de cada cambio. fn se llama desde otras goroutines y debe
// volver rapido. Devuelve la funcion para dejar de escuchar.
func (a *App) Subscribe(fn func(Event)) (cancel func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := a.nextSub
	a.nextSub++
	a.subs[id] = fn
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.subs, id)
	}
}

func (a *App) emit(e Event) {
	a.mu.Lock()
	subs := make([]func(Event), 0, len(a.subs))
	for _, fn := range a.subs {
		subs = append(subs, fn)
	}
	a.mu.Unlock()
	for _, fn := range subs {
		fn(e)
	}
}

type CreateOptions struct {
	Settings
	Provider   string
	Version    string
	AcceptEULA bool // solo true si el usuario marco la casilla

	Addons []Wanted // se instalan al iniciar por primera vez
	Pack   *Wanted  // modpack; Provider y Version son los suyos
	Icon   []byte   // server-icon.png, ya preparado con ReadIcon
}

// Create prepara la carpeta de un servidor nuevo. Las descargas se hacen al iniciarlo.
func (a *App) Create(o CreateOptions) (*Server, error) {
	return a.create(&o, nil)
}

// create comprueba las opciones, crea la carpeta y la registra. fill puede añadir
// archivos antes de que el servidor exista para la app; si falla, no queda nada.
func (a *App) create(o *CreateOptions, fill func(dir string) error) (*Server, error) {
	if !o.AcceptEULA {
		return nil, errors.New(idioma.T("para crear un servidor tienes que aceptar la EULA de Minecraft: ") + config.EULAURL)
	}
	o.Name = strings.TrimSpace(o.Name)
	if err := o.Settings.Validate(); err != nil {
		return nil, err
	}
	if _, err := provider.Get(o.Provider); err != nil {
		return nil, err
	}
	if o.Version == "" {
		return nil, errors.New(idioma.T("falta elegir la versión de Minecraft"))
	}
	if why := BedrockReason(o.Provider, o.Version); o.Bedrock && why != "" {
		return nil, errors.New("Bedrock " + why)
	}
	if o.Provider == provider.BedrockID {
		if why := provider.BedrockSystem(); why != "" {
			return nil, errors.New(why)
		}
		if fill != nil {
			return nil, errors.New(idioma.T("un mundo de Java no se puede abrir en un servidor solo de Bedrock"))
		}
		if o.Gamemode == "spectator" {
			return nil, errors.New(idioma.T("Bedrock no permite empezar como espectador"))
		}
		o.NonPremium = false // siempre con cuenta de Microsoft
	}
	id, dir, err := a.newDir(o.Name)
	if err != nil {
		return nil, err
	}
	s := newServer(a, id, dir, profile{Provider: o.Provider, Version: o.Version, Pending: o.Addons, Pack: o.Pack})
	if fill != nil {
		err = fill(dir)
	}
	if err == nil {
		err = config.AcceptEULA(dir)
	}
	if err == nil && len(o.Icon) > 0 {
		err = s.SetIcon(o.Icon)
	}
	if err == nil {
		err = s.write(o.Settings)
	}
	if err != nil {
		os.RemoveAll(dir) // recien creada por newDir: no puede contener un mundo
		return nil, err
	}
	a.mu.Lock()
	a.servers = append(a.servers, s)
	a.mu.Unlock()
	return s, nil
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

// newDir crea una carpeta que no existia: nunca reutiliza la de otro mundo.
func (a *App) newDir(name string) (id, dir string, err error) {
	plain := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n").Replace(strings.ToLower(name))
	base := strings.Trim(slugRE.ReplaceAllString(plain, "-"), "-")
	if len(base) > 32 {
		base = strings.TrimRight(base[:32], "-")
	}
	// El prefijo evita nombres reservados de Windows, como "con" o "nul".
	base = strings.TrimRight("mc-"+base, "-")
	id = base
	for i := 2; ; i++ {
		dir = filepath.Join(a.serversDir(), id)
		err = os.Mkdir(dir, 0o755)
		if !os.IsExist(err) {
			return id, dir, err
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
}

// FreePort devuelve el primer puerto que no usa otro servidor ni otro programa.
func (a *App) FreePort() int {
	used := a.usedPorts(nil)
	port := DefaultPort
	for used[port] || lan.PortBusy(port) {
		port++
	}
	return port
}

// Active indica si hay algo encendido o trabajando.
func (a *App) Active() bool {
	a.mu.Lock()
	importing := a.importing > 0
	a.mu.Unlock()
	return importing || slices.ContainsFunc(a.Servers(), func(s *Server) bool { return s.Snapshot().State != Stopped })
}

// Shutdown apaga todo guardando los mundos. Si alguno no responde en el plazo,
// lo fuerza y devuelve un error para que se pueda avisar.
func (a *App) Shutdown(timeout time.Duration) error {
	a.mu.Lock()
	a.close()
	a.mu.Unlock()
	a.imports.Wait() // la cancelacion se atiende enseguida
	servers := a.Servers()
	for _, s := range servers {
		s.Stop()
	}
	deadline := time.After(timeout)
	for _, s := range servers {
		select {
		case <-s.idle():
		case <-deadline:
			for _, s := range servers {
				s.Kill()
			}
			return errors.New(idioma.T("un servidor no respondió a tiempo y se cerró a la fuerza; puede haberse perdido el último progreso"))
		}
	}
	return nil
}
