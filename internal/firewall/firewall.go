// Package firewall mira si el firewall de este equipo deja entrar a los amigos y, con
// permiso, abre solo el puerto del servidor y solo para la red local.
package firewall

import (
	"context"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

type State int

const (
	Unknown State = iota // hay un firewall, pero no deja ver sus reglas
	Open
	Blocked
)

// Target es lo que hay que dejar pasar.
type Target struct {
	Port    int
	Bedrock int    // puerto para jugadores de Bedrock, TCP y UDP; 0 si no hay
	Java    string // programa que escucha
	Subnet  string // red local, como 192.168.1.0/24
	Iface   string
}

type hole struct {
	port  int
	proto string
}

func (t Target) holes() []hole {
	out := []hole{{t.Port, "tcp"}}
	if t.Bedrock != 0 && t.Bedrock != t.Port { // iguales en un servidor solo de Bedrock
		out = append(out, hole{t.Bedrock, "tcp"})
	}
	if t.Bedrock != 0 {
		out = append(out, hole{t.Bedrock, "udp"})
	}
	return out
}

// every da el peor resultado: basta un puerto cerrado para que alguien no entre.
func (t Target) every(state func(hole) State) State {
	worst := Open
	for _, h := range t.holes() {
		switch s := state(h); {
		case s == Blocked:
			return Blocked
		case s == Unknown:
			worst = Unknown
		}
	}
	return worst
}

type Report struct {
	State State
	Name  string // nombre del firewall; vacio si no se reconoce ninguno
}

// Check no cambia nada ni pide permisos. Puede tardar unos segundos.
func Check(t Target) Report {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return check(ctx, t)
}

// ErrDenied indica que no se dio permiso de administrador.
var ErrDenied = idioma.Error("no se dio permiso, así que el firewall sigue igual")

// Allow abre el puerto. El sistema pide permiso de administrador en su ventana.
func Allow(t Target) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return allow(ctx, t)
}
