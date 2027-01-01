package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"slices"
	"strconv"
	"time"

	"github.com/galleto/CraftEnCasa/internal/awake"
	"github.com/galleto/CraftEnCasa/internal/doorman"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// Cookie-saver: sin nadie jugando, el servidor guarda y se apaga, y el portero se queda en su
// lugar. Cuando alguien quiere entrar, lo vuelve a encender.

const (
	SaverTitle = "Cookie-saver"
	SaverHelp  = "Si nadie juega se duerme, y despierta cuando alguien entra"
	SaverMore  = "Dormido casi no usa memoria ni procesador. Para que cuide la entrada, deja la app abierta y la PC encendida."
	SleepText  = "El servidor está dormido para ahorrar. Se despierta solo cuando alguien intenta entrar."
	WakeNow    = "Despertar ahora"
)

// SleepOptions son los minutos sin nadie antes de dormirse.
var SleepOptions = []int{0, 5, 10, 30, 60}

func SleepLabel(minutes int) string {
	if minutes == 0 {
		return idioma.T("Nunca")
	}
	return fmt.Sprintf(idioma.T("%d min"), minutes)
}

var (
	napUnit   = time.Minute // las pruebas lo acortan
	keepAwake = awake.Hold
)

const rouseWait = 50 * time.Second // lo que se hace esperar a los de Bedrock

// vigil no deja que la PC se suspenda mientras alguien juega o puede llegar alguien de lejos. Con s.mu tomado.
func (s *Server) vigil() {
	need := s.state == Running && len(s.players) > 0 || s.far != nil
	if need && s.release == nil {
		s.release = keepAwake()
	} else if !need && s.release != nil {
		go s.release()
		s.release = nil
	}
}

// tend cuenta el tiempo sin jugadores. Con s.mu tomado.
func (s *Server) tend() {
	s.vigil()
	busy := len(s.players) > 0
	if s.nap != nil {
		s.nap.Stop()
		s.nap = nil
	}
	if s.state == Running && !busy && s.profile.Sleep > 0 {
		s.nap = time.AfterFunc(time.Duration(s.profile.Sleep)*napUnit, s.doze)
	}
}

// doze apaga el servidor sin cerrar sus entradas; rest termina de acostarlo.
func (s *Server) doze() {
	s.mu.Lock()
	port := s.inner
	if s.profile.Provider != provider.BedrockID {
		port = s.bedrock
	}
	s.mu.Unlock()
	look := lookOf(port)

	s.mu.Lock()
	if s.state != Running || len(s.players) > 0 || s.saving != nil || s.farBusy {
		s.tend() // ya no es momento
		s.mu.Unlock()
		return
	}
	s.look, s.dozing = look, true
	s.state, s.message = Stopping, idioma.T("Guardando el mundo")
	s.tend()
	io.WriteString(s.stdin, "stop\n")
	s.mu.Unlock()
	s.changed()
}

// lookOf guarda lo que el servidor contesta a un Minecraft de Bedrock que solo lo mira: dormido
// se repite, porque el juego pregunta eso antes de intentar entrar.
func lookOf(port int) []byte {
	if port == 0 {
		return nil
	}
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true}}
	r, err := c.Get("http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/v1/join")
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	r.Body = io.NopCloser(io.LimitReader(r.Body, 1<<20))
	r.Close = true
	b, err := httputil.DumpResponse(r, true)
	if err != nil {
		return nil
	}
	return b
}

// rest deja al portero donde estaba el servidor, que ya termino.
func (s *Server) rest(set Settings) {
	var guards []*doorman.Doorman
	var err error
	if !s.pure() { // en Bedrock el portero ya estaba delante
		look := func() ([]byte, bool) { return s.glance() }
		opts := []doorman.Options{{Home: true, V4: true, Port: set.Port,
			Asleep: func(name string) string { return s.asleep(name, false) }}}
		if set.Bedrock {
			opts = append(opts, doorman.Options{Home: true, V4: true, Port: set.BedrockPort, Knock: func(string, string) {},
				Glance: look, Rouse: func() bool { s.Wake(); return false }})
		}
		for _, o := range opts {
			var d *doorman.Doorman
			for range 20 { // el sistema puede tardar en soltar el puerto
				if d, err = doorman.Open(o); err == nil {
					guards = append(guards, d)
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
			if err != nil {
				break
			}
		}
	}
	s.mu.Lock()
	stay := s.dozing && err == nil // pudo llegar la orden de apagarlo del todo
	s.dozing = false
	if stay {
		s.guards = guards
		s.state, s.message, s.done, s.total = Sleeping, idioma.T(SleepText), 0, 0
		s.players, s.cmd, s.stdin = nil, nil, nil
	}
	s.mu.Unlock()
	if stay {
		s.changed()
		return
	}
	for _, d := range guards {
		d.Close()
	}
	if err != nil {
		err = errors.New(idioma.T("el servidor se apagó en vez de dormirse: otro programa ocupó su puerto"))
	}
	s.finish("", err)
}

// Wake enciende un servidor dormido.
func (s *Server) Wake() error {
	set, err := s.Settings()
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.state != Sleeping {
		s.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	guards := s.guards
	s.guards, s.cancel, s.rising = nil, cancel, ctx
	s.state, s.message = Working, idioma.T("Despertando")
	s.mu.Unlock()
	s.changed()
	go func() {
		for _, d := range guards {
			d.Retire()
		}
		s.boot(ctx, set)
	}()
	return nil
}

// asleep es lo que se contesta a los de Java si el servidor no esta listo; vacio si lo esta.
// name vacio es que solo miran la lista: eso no lo despierta.
func (s *Server) asleep(name string, far bool) string {
	s.mu.Lock()
	state, dozing := s.state, s.dozing
	s.mu.Unlock()
	switch {
	case state == Working || state == Starting:
		return idioma.T("El servidor se está despertando. Vuelve a entrar en un minuto.")
	case state == Stopping && dozing:
		return idioma.T("El servidor se acaba de dormir. Vuelve a entrar en un momento y se despertará.")
	case state != Sleeping:
		return ""
	case name == "":
		return idioma.T("Durmiendo. Entra para despertarlo.")
	}
	if far { // desde internet, solo lo despierta alguien de la lista
		list, err := s.Allowed()
		if err != nil || !slices.ContainsFunc(list, func(e Allowed) bool { return e.Name == name }) {
			return idioma.T("El servidor está dormido y todavía no estás en su lista. Pídele al dueño que lo despierte.")
		}
	}
	s.Wake()
	return idioma.T("¡Despertaste al servidor! Vuelve a entrar en un minuto.")
}

// glance es lo que ven los de Bedrock que solo miran, y si hay que usarlo.
func (s *Server) glance() (look []byte, asleep bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.look, s.state != Running && (s.state == Sleeping || s.dozing || s.rising != nil)
}

// rouse despierta al servidor y espera a que este listo: en Bedrock no se le puede explicar
// nada al jugador, pero tarda pocos segundos.
func (s *Server) rouse() bool {
	for end := time.Now().Add(rouseWait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		s.mu.Lock()
		state, rising, dozing := s.state, s.rising, s.dozing
		s.mu.Unlock()
		switch {
		case state == Running:
			return true
		case state == Sleeping:
			s.Wake()
		case state == Stopped || state == Stopping && !dozing || rising != nil && rising.Err() != nil:
			return false
		}
	}
	return false
}

// Si el servidor se cae mientras funcionaba, se enciende otra vez: quien lo cuida puede no estar.
const (
	reviveMost  = 3 // en una hora; si sigue cayendose, algo esta mal y se queda apagado
	reviveEvery = time.Hour
)

// revive apunta la caida y dice si se vuelve a intentar. Con s.mu tomado.
func (s *Server) revive() bool {
	s.falls = slices.DeleteFunc(s.falls, func(t time.Time) bool { return time.Since(t) > reviveEvery })
	if s.state != Running || len(s.falls) >= reviveMost {
		return false
	}
	s.falls = append(s.falls, time.Now())
	if s.saving != nil {
		s.saving()
	}
	// Igual que al dormirse: el portero cuida la entrada hasta que vuelva.
	s.look, s.dozing, s.players = nil, true, nil
	s.state, s.message = Stopping, idioma.T("Se cayó; encendiéndolo otra vez")
	s.tend()
	return true
}

// FellText cuenta la ultima caida; vacio si no hubo.
func FellText(v Snapshot) string {
	if v.Fell.IsZero() {
		return ""
	}
	return fmt.Sprintf(idioma.T("El servidor se cayó a las %s y la app lo encendió otra vez. Si se repite, reporta el problema."), v.Fell.Format("15:04"))
}
