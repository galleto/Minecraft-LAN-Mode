package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
	"github.com/galleto/CraftEnCasa/internal/doorman"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// Un servidor a distancia es igual que uno local, con una entrada desde internet que solo
// existe mientras esta encendido y el usuario la abrio.

const (
	FarTitle  = "Para que tus amigos entren por internet"
	FarSteps  = "1. Pulsa Iniciar.\n2. Aquí mismo, pulsa Dejarlos entrar.\n3. Mándales la invitación: ellos solo abren su Minecraft."
	FarMine   = "¿Tú también juegas? En esta compu o en tu WiFi entra con:"
	FarNotIt  = "Solo sirve en tu casa. A tus amigos mándales la invitación de arriba."
	FarOpen   = "Dejarlos entrar"
	FarClose  = "Cerrar la entrada"
	FarHelp   = "Tus amigos todavía no pueden entrar. Pulsa el botón y te doy la invitación para mandarles."
	FarBusy   = "Abriendo la entrada…"
	FarList   = "Solo entra quien esté en tu lista. Si alguien más lo intenta, te aviso y tú decides."
	FarSecret = "Esta dirección es la de tu casa: mándala solo a gente de confianza. El servicio sslip.io la traduce para Minecraft; la partida no pasa por ahí."
	FarAdded  = "A distancia, la lista de permitidos siempre está activa: sin ella podría entrar cualquiera."
	FarPhones = "Los de Bedrock tienen su propia invitación. Mándasela y acéptalos cuando salga su nombre."

	FarStays = "Abierta hasta que apagues el servidor o cierres la app."
	FarStay  = "Dejarla hasta apagar"
	FarLimit = "Cerrarla a las 12 horas"
	FarMore  = "12 horas más"

	farMost = 40 * 24 * time.Hour // tope del permiso, aunque se elija hasta apagar
	farAsk  = "Se abrirá una sola entrada, la de este servidor, y se quedará cuidada por la app. Se cierra al apagarlo o al cerrar la app."
	farAuto = " También a las 12 horas, si nadie juega; después puedes elegir que se quede abierta."
	farPC   = " Mientras tanto, la PC no se suspenderá sola."
)

var ( // las pruebas los acortan
	farLife  = 12 * time.Hour
	farWarn  = 15 * time.Minute // cuanto antes se avisa
	farAgain = 5 * time.Minute  // con gente jugando, cada cuanto se vuelve a mirar
)

// FarUntilText dice cuando se cierra la entrada.
func FarUntilText(v Snapshot) string {
	if v.FarStay {
		return idioma.T(FarStays)
	}
	if time.Now().After(v.FarUntil) {
		return idioma.T("Se cerrará cuando nadie esté jugando.")
	}
	return fmt.Sprintf(idioma.T("Se cierra sola a las %s, si nadie juega."), v.FarUntil.Format("15:04"))
}

// FarSoonText avisa de que ya casi se cierra.
func FarSoonText(v Snapshot) string {
	return fmt.Sprintf(idioma.T("La entrada de %s se cierra a las %s. Si quieres que sigan entrando, dale 12 horas más."), v.Name, v.FarUntil.Format("15:04"))
}

// farCount prepara el aviso y el cierre. Con s.mu tomado.
func (s *Server) farCount() {
	if s.farTimer != nil {
		s.farTimer.Stop()
		s.farTimer = nil
	}
	if s.far == nil || s.profile.FarStay {
		return
	}
	left := time.Until(s.farUntil)
	wait := left - farWarn
	if left <= 0 {
		wait = farAgain
	} else if wait <= 0 {
		wait = left
	}
	s.farTimer = time.AfterFunc(wait, s.farTick)
}

func (s *Server) farTick() {
	s.mu.Lock()
	if s.far == nil || s.profile.FarStay {
		s.mu.Unlock()
		return
	}
	quiet := len(s.players) == 0 && (s.state == Running || s.state == Sleeping) // y nadie lo esta despertando
	if quiet && !time.Now().Before(s.farUntil) {
		s.mu.Unlock()
		s.CloseFar()
		return
	}
	s.farCount()
	s.mu.Unlock()
	s.changed()
}

// FarExtend da otras 12 horas desde ahora.
func (s *Server) FarExtend() {
	s.mu.Lock()
	s.farUntil = time.Now().Add(farLife)
	s.farCount()
	s.mu.Unlock()
	s.changed()
}

// SetFarStay elige si la entrada se queda abierta hasta apagar el servidor. Se recuerda.
func (s *Server) SetFarStay(on bool) error {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	p.FarStay = on
	if err := s.saveProfile(p); err != nil {
		return err
	}
	s.FarExtend()
	return nil
}

// FarAskText explica que pasara al abrir.
func FarAskText(v Snapshot) string {
	text := idioma.T(farAsk)
	if !v.FarStay {
		text += idioma.T(farAuto)
	}
	text += idioma.T(farPC)
	if firewall.NeedsPermission() {
		text += idioma.T(" Tu sistema te pedirá permiso.")
	}
	return text
}

type farEntry interface {
	Address() netip.Addr
	Close()
}

var openEntry = func(ctx context.Context, o cookieremote.EntryOptions) (farEntry, error) { // las pruebas lo sustituyen
	e, err := cookieremote.Open(ctx, o)
	if err != nil {
		return nil, err
	}
	return e, nil
}

// OpenFar deja entrar desde internet. Puede tardar: el sistema pide permiso.
// admin es como pedirlo en una terminal; nil usa una ventana.
func (s *Server) OpenFar(admin []string) error {
	s.mu.Lock()
	switch {
	case !s.profile.Remote:
		s.mu.Unlock()
		return errors.New(idioma.T("este servidor es solo para tu red"))
	case s.state != Running:
		s.mu.Unlock()
		return errors.New(idioma.T("el servidor tiene que estar en línea"))
	case s.farStop != nil:
		s.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	to, pure, offline, bedrock := s.port, s.profile.Provider == provider.BedrockID, s.offline, s.bedrock
	if pure && s.inner != 0 {
		to = s.inner
	}
	s.farStop, s.farBusy = cancel, true
	last := s.farGone
	s.mu.Unlock()
	s.changed()
	if last != nil {
		<-last // la entrada anterior puede estar soltando el puerto
	}

	var e farEntry
	port, err := s.farPort()
	opts := doorman.Options{Port: port, To: to, Glance: s.glance, Rouse: s.rouse,
		Asleep: func(name string) string { return s.asleep(name, true) }}
	switch {
	case pure:
		opts.Knock = func(name, xuid string) { go s.bedrockKnock(name, xuid, true) }
	case offline:
		opts.Check = s.checkFar
	}
	if !pure {
		opts.Bedrock = bedrock
	}
	var d *doorman.Doorman
	if err == nil {
		d, err = doorman.Open(opts)
	}
	if err == nil {
		e, err = openEntry(ctx, cookieremote.EntryOptions{Port: port, Life: farMost, Changed: s.changed,
			Wall: func(ctx context.Context) (func(), error) {
				return firewall.OpenBriefly(ctx, port, farMost+time.Minute, "", admin)
			}})
	}
	s.mu.Lock()
	late := ctx.Err() != nil // se apago o se cancelo mientras tanto
	if !late {
		s.farBusy = false
	}
	if err != nil || late {
		if !late {
			s.farStop = nil
		}
		cancel()
	} else {
		s.far, s.door = e, d
		d = nil
		s.farUntil = time.Now().Add(farLife)
		s.farCount()
		s.vigil()
	}
	s.mu.Unlock()
	if d != nil {
		d.Close()
	}
	if late && e != nil {
		e.Close()
	}
	s.changed()
	switch {
	case late:
		return errors.New(idioma.T("la entrada no se abrió: se canceló o el servidor se apagó"))
	case errors.Is(err, cookieremote.ErrVPN):
		return errors.New(idioma.T("apaga tu VPN y vuelve a intentarlo"))
	case errors.Is(err, cookieremote.ErrNoV6):
		return errors.New(idioma.T("tu internet no tiene IPv6, y por ahora solo se puede entrar por ahí. Pregunta a tu compañía si te la puede activar"))
	}
	return err
}

// CloseFar cierra la entrada y sigue con el servidor encendido.
func (s *Server) CloseFar() {
	s.mu.Lock()
	wait := s.dropFar()
	s.mu.Unlock()
	wait()
	s.changed()
}

// dropFar olvida la entrada y devuelve como esperar a que se cierre. Con s.mu tomado.
func (s *Server) dropFar() func() {
	e, d, stop := s.far, s.door, s.farStop
	s.far, s.door, s.farStop, s.farBusy = nil, nil, nil, false
	s.farCount()
	s.vigil()
	if stop != nil {
		stop()
	}
	if d == nil && e == nil {
		return func() {}
	}
	gone := make(chan struct{})
	s.farGone = gone
	return func() {
		defer close(gone)
		if d != nil {
			d.Close()
		}
		if e != nil {
			e.Close()
		}
	}
}

// farAddress es la direccion para los de fuera; vacia si esta cerrada. Con s.mu tomado.
func (s *Server) farAddress() string {
	if s.far == nil {
		return ""
	}
	if a := s.far.Address(); a.IsValid() {
		return farName(a)
	}
	go s.dropFar()() // se cerro sola
	return ""
}

// farName escribe la direccion como un nombre: Minecraft no acepta una IPv6 tal cual.
// sslip.io solo traduce el nombre, que ya lleva la direccion dentro; la partida no pasa por ahi.
func farName(a netip.Addr) string {
	text := a.String()
	if strings.HasSuffix(text, ":") { // un nombre no puede acabar en guion
		text = a.StringExpanded()
	}
	return strings.ReplaceAll(text, ":", "-") + ".sslip.io"
}

// farPort es donde atiende el portero. No cambia, para que las invitaciones sigan sirviendo.
func (s *Server) farPort() (int, error) {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	used := s.app.usedPorts(s)
	port := p.FarPort
	if port == 0 {
		port = 24600
	}
	for used[port] || port == s.Snapshot().Port || lan.PortBusy(port) {
		port++
	}
	if port > 65535 {
		return 0, errors.New(idioma.T("no hay un puerto libre para la entrada"))
	}
	if port == p.FarPort {
		return port, nil
	}
	p.FarPort = port
	return port, s.saveProfile(p)
}

const farFirst = "1. Con el internet que vas a usar, abre test-ipv6.com. Si dice que no tienes IPv6, no vas a poder entrar: prueba con otra red.\n"

// FarInvite es el mensaje para mandar a un amigo.
func FarInvite(v Snapshot) string {
	if v.Pure() {
		return FarBedrockInvite(v)
	}
	return fmt.Sprintf(idioma.T(`¡Entra a mi servidor de Minecraft Java!

%s2. Abre Minecraft Java %s.
3. Multijugador > Añadir servidor, y pega esta dirección completa:
%s

La primera vez no te va a dejar: avísame, me sale tu nombre y te acepto. Luego vuelve a entrar.
No compartas la dirección: es la de mi casa.`), idioma.T(farFirst), v.Version, net.JoinHostPort(v.FarAddress, strconv.Itoa(v.FarPort)))
}

// FarBedrockInvite es para quien juega en Bedrock, tambien si el servidor es de Java.
func FarBedrockInvite(v Snapshot) string {
	return fmt.Sprintf(idioma.T(`¡Entra a mi servidor de Minecraft Bedrock!

%s2. Mándame tu nombre de Xbox para ponerte en la lista. Cópialo de tu perfil: importan los espacios y los números del final.
3. En Minecraft: Jugar > Servidores > Agregar servidor.
Dirección: %s
Puerto: %d

Si no te deja entrar, avísame: me sale tu nombre para aceptarte.
No compartas la dirección: es la de mi casa.`), idioma.T(farFirst), v.FarAddress, v.FarPort)
}
