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
	FarEach   = "Cada amigo tiene su propia dirección, para que nadie entre con su nombre. Cópiala junto al suyo en Jugadores."
	FarSecret = "Esta dirección es la de tu casa: mándala solo a gente de confianza. El servicio sslip.io la traduce para Minecraft; la partida no pasa por ahí."
	FarAdded  = "A distancia, la lista de permitidos siempre está activa: sin ella podría entrar cualquiera."
	FarPhones = "Los de Bedrock no necesitan dirección propia: entran con su cuenta de Microsoft. Mándales la invitación de Bedrock y acéptalos cuando salga su nombre."

	farLife = 12 * time.Hour
	farAsk  = "Se abrirá una sola entrada, la de este servidor, y se quedará cuidada por la app. Se cierra al apagarlo, al cerrar la app o a las 12 horas."
)

// FarAskText explica que pasara al abrir.
func FarAskText() string {
	if firewall.NeedsPermission() {
		return idioma.T(farAsk) + idioma.T(" Tu sistema te pedirá permiso.")
	}
	return idioma.T(farAsk)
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
	s.mu.Unlock()
	s.changed()

	var e farEntry
	port, err := s.farPort()
	opts := doorman.Options{Port: port, To: to}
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
		e, err = openEntry(ctx, cookieremote.EntryOptions{Port: port, Life: farLife, Changed: s.changed,
			Wall: func(ctx context.Context) (func(), error) {
				return firewall.OpenBriefly(ctx, port, farLife+time.Minute, "", admin)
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
	if stop != nil {
		stop()
	}
	return func() {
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
	return javaInvite("", net.JoinHostPort(v.FarAddress, strconv.Itoa(v.FarPort)), v.Version,
		idioma.T("Si dice que no estás en la lista, avísame: me sale tu nombre para aceptarte.\nNo compartas la dirección: es la de mi casa."))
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

func personalInvite(name, address, version string) string {
	return javaInvite(name, address, version, idioma.T("Esta dirección es solo para ti y solo sirve con el nombre ")+name+idioma.T(". No se la pases a nadie: con ella entrarían como si fueras tú."))
}

func javaInvite(name, address, version, end string) string {
	if name != "" {
		name = ", " + name
	}
	return fmt.Sprintf(idioma.T(`¡Entra a mi servidor de Minecraft Java%s!

%s2. Abre Minecraft Java %s.
3. Multijugador > Añadir servidor, y pega esta dirección completa:
%s

%s`), name, idioma.T(farFirst), version, address, end)
}
