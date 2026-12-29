// Package core es la logica comun de la ventana y de la terminal.
package core

import (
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

	"github.com/galleto/Minecraft-LAN-Mode/internal/config"
	"github.com/galleto/Minecraft-LAN-Mode/internal/lan"
	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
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
}

// DefaultDataDir es donde se guardan servidores, copias y Java.
func DefaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "MinecraftLANMode"), nil
}

// Open carga los servidores guardados. Los perfiles dañados no impiden abrir
// la app: se devuelven como avisos.
func Open(dataDir string) (*App, []error, error) {
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, nil, err
	}
	a := &App{dataDir: dataDir, subs: map[int]func(Event){}}
	if err := os.MkdirAll(a.serversDir(), 0o755); err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(a.serversDir())
	if err != nil {
		return nil, nil, err
	}
	var warnings []error
	for _, e := range entries {
		dir := filepath.Join(a.serversDir(), e.Name())
		b, err := os.ReadFile(filepath.Join(dir, profileFile))
		if os.IsNotExist(err) {
			continue
		}
		var p profile
		if err == nil {
			err = json.Unmarshal(b, &p)
		}
		if err != nil {
			warnings = append(warnings, fmt.Errorf("no se pudo leer el servidor %q: %w", e.Name(), err))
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
}

// Create prepara la carpeta de un servidor nuevo. Las descargas se hacen al iniciarlo.
func (a *App) Create(o CreateOptions) (*Server, error) {
	if !o.AcceptEULA {
		return nil, errors.New("para crear un servidor tienes que aceptar la EULA de Minecraft: " + config.EULAURL)
	}
	o.Name = strings.TrimSpace(o.Name)
	if err := o.Settings.Validate(); err != nil {
		return nil, err
	}
	if _, err := provider.Get(o.Provider); err != nil {
		return nil, err
	}
	if o.Version == "" {
		return nil, errors.New("falta elegir la versión de Minecraft")
	}
	id, dir, err := a.newDir(o.Name)
	if err != nil {
		return nil, err
	}
	s := newServer(a, id, dir, profile{Provider: o.Provider, Version: o.Version})
	err = s.write(o.Settings)
	if err == nil {
		err = config.AcceptEULA(dir)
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
	used := map[int]bool{}
	for _, s := range a.Servers() {
		if set, err := s.Settings(); err == nil {
			used[set.Port] = true
		}
	}
	port := DefaultPort
	for used[port] || lan.PortBusy(port) {
		port++
	}
	return port
}

// Active indica si hay algo encendido o trabajando.
func (a *App) Active() bool {
	return slices.ContainsFunc(a.Servers(), func(s *Server) bool { return s.Snapshot().State != Stopped })
}

// Shutdown apaga todo guardando los mundos. Si alguno no responde en el plazo,
// lo fuerza y devuelve un error para que se pueda avisar.
func (a *App) Shutdown(timeout time.Duration) error {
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
			return errors.New("un servidor no respondió a tiempo y se cerró a la fuerza; puede haberse perdido el último progreso")
		}
	}
	return nil
}
