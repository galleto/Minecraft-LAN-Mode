package core

import (
	"context"
	"errors"
	"time"

	"github.com/galleto/CraftEnCasa/internal/cookieremote"
	"github.com/galleto/CraftEnCasa/internal/firewall"
)

// Probar la conexion: dice si alguien de otra casa podria entrar a este equipo.

const (
	RemoteTry     = "Probar mi conexión"
	RemoteTryAsk  = "¿Tu internet sirve para jugar a distancia?"
	RemoteTryHelp = "Depende de tu módem y de tu compañía. Pruébalo antes de invitar a alguien."
	RemoteLooking = "Preguntando a tu equipo y a tu módem…"
	RemoteStart   = "Hacer la prueba"
	RemoteLife    = 10 * time.Minute

	RemoteHow = "Abre este enlace en tu celular con el WiFi apagado, usando tus datos. O mándaselo a un amigo que esté en su casa."
	// Sin esto, un celular sin IPv6 parece un fallo de la casa.
	RemoteNeedsV6 = "Antes, abre test-ipv6.com en ese celular: si dice que no tiene IPv6, el enlace no cargará, pero eso no quiere decir que tu internet falle. Prueba con otra persona."
	// El enlace lleva la direccion de la casa.
	RemotePrivate = "El enlace muestra la dirección de tu internet: mándalo solo a gente de confianza. Deja de servir al terminar la prueba."
	remoteAsk     = "Durante 10 minutos, quien tenga el enlace podrá abrir una página de prueba en este equipo. No muestra nada tuyo y se cierra sola."
	remoteAdmin   = " Tu sistema te pedirá permiso para dejar entrar la prueba."
)

// RemoteStartText explica que pasara al empezar.
func RemoteStartText() string {
	if firewall.NeedsPermission() {
		return remoteAsk + remoteAdmin
	}
	return remoteAsk
}

type Verdict int

const (
	RemoteMaybe Verdict = iota // hay que probarlo
	RemoteYes
	RemoteNo
)

type RemoteAnswer struct {
	Verdict     Verdict
	Title, Text string
}

const remoteAskISP = "Puedes llamar a tu compañía de internet y pedir una \"IP pública\". Algunas la dan gratis y otras la cobran."

// RemoteLook mira sin abrir nada.
func RemoteLook(ctx context.Context) RemoteAnswer { return remoteFirst(cookieremote.Look(ctx)) }

func remoteFirst(r cookieremote.Report) RemoteAnswer {
	switch {
	case r.VPN:
		return RemoteAnswer{RemoteNo, "Apaga tu VPN", "Tienes una VPN encendida y con ella la prueba no sería real. Apágala y vuelve a intentarlo."}
	case !r.V4.IsValid() && !r.V6.IsValid():
		return RemoteAnswer{RemoteNo, "No hay conexión", "Conecta este equipo a internet y vuelve a intentarlo."}
	case !r.Possible():
		return RemoteAnswer{RemoteNo, "Con tu internet actual no se puede", "Tu casa comparte su dirección de internet con otras, o tienes dos módems seguidos, así que nadie de fuera puede encontrarla. No es culpa de tu PC ni de la app. " + remoteAskISP}
	case r.V6.IsValid() && r.Modem == cookieremote.ModemPublic:
		return RemoteAnswer{RemoteMaybe, "Tu internet pinta muy bien", "Hay dos caminos para que entren tus amigos. Falta comprobarlo desde fuera."}
	case r.Modem == cookieremote.ModemPublic:
		return RemoteAnswer{RemoteMaybe, "Tu internet pinta bien", "Tu módem parece aceptar visitas. Falta comprobarlo desde fuera."}
	case r.V6.IsValid():
		return RemoteAnswer{RemoteMaybe, "Tu internet podría servir", "Tienes la conexión más nueva, la IPv6, pero solo podrán entrar por ahí los amigos que también la tengan. Falta comprobarlo desde fuera."}
	}
	return RemoteAnswer{RemoteMaybe, "No se puede saber todavía", "Tu módem no contesta. La prueba lo volverá a intentar con permiso."}
}

// StartRemoteTest abre la pagina de prueba. admin es como pedir permiso; nil usa una ventana.
func StartRemoteTest(ctx context.Context, admin []string, changed func()) (*cookieremote.Test, error) {
	t, err := cookieremote.Start(ctx, cookieremote.Options{Life: RemoteLife, Page: remotePage, Changed: changed,
		Wall: func(ctx context.Context, port int) (func(), error) {
			return firewall.OpenBriefly(ctx, port, RemoteLife+time.Minute, "", admin)
		}})
	switch {
	case errors.Is(err, cookieremote.ErrVPN):
		return nil, errors.New("apaga tu VPN y vuelve a intentarlo")
	case errors.Is(err, cookieremote.ErrNoWay):
		return nil, errors.New("tu módem no deja abrir la entrada desde la app, así que no hay nada que probar")
	}
	return t, err
}

// RemoteResult dice como va la prueba, o como quedo.
func RemoteResult(s cookieremote.Status) RemoteAnswer {
	switch {
	case s.Outside && s.V4:
		return RemoteAnswer{RemoteYes, "¡Tu internet es apto!", "Alguien entró desde fuera de tu casa. Por ahora, el servidor a distancia solo funciona con amigos que tengan IPv6."}
	case s.Outside:
		return RemoteAnswer{RemoteYes, "¡Tu internet es apto!", "Alguien entró desde fuera de tu casa por la conexión nueva (IPv6). Podrán entrar los amigos a los que les abra el enlace."}
	case s.Ended:
		return RemoteAnswer{RemoteNo, "Nadie pudo entrar desde fuera", "Si alguien abrió el enlace y no cargó, tu módem bloquea la entrada o su internet no es compatible con el tuyo. Prueba con otra persona antes de darlo por perdido. " + remoteAskISP}
	case s.Inside:
		return RemoteAnswer{RemoteMaybe, "Eso fue desde tu mismo WiFi", "La página abrió, pero hay que probar desde otra red: apaga el WiFi del celular y usa tus datos."}
	}
	return RemoteAnswer{RemoteMaybe, "Esperando a que alguien abra el enlace…", "Si sale una página verde que dice \"Sí se puede\", funcionó."}
}

const remotePage = `<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>Prueba de conexión</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#1b1f1a;color:#f3eddc;font:18px/1.5 system-ui,sans-serif}main{max-width:24em;margin:1em;padding:2em;border:2px solid #6cc551;border-radius:14px;background:#242a25;text-align:center}h1{margin:0 0 .4em;color:#6cc551}</style>
<main><h1>¡Sí se puede!</h1><p>Desde aquí puedes llegar a la PC de tu amigo. Avísale que te abrió esta página.</p><p>Ya puedes cerrarla.</p></main></html>`
