// Package firewall mira si el firewall de este equipo deja entrar a los amigos y, con
// permiso, abre solo el puerto del servidor y solo para la red local.
package firewall

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

type State int

const (
	Unknown State = iota // hay un firewall, pero no deja ver sus reglas
	Open
	Blocked
)

// Target es lo que hay que dejar pasar.
type Target struct {
	Port   int
	Java   string // programa que escucha
	Subnet string // red local, como 192.168.1.0/24
	Iface  string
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
var ErrDenied = errors.New("no se dio permiso, así que el firewall sigue igual")

// Allow abre el puerto. El sistema pide permiso de administrador en su ventana.
func Allow(t Target) error {
	argv, err := elevated(t)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	hide(cmd)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if denied(err, string(out)) {
		return ErrDenied
	}
	if lines := strings.Fields(string(out)); len(lines) > 0 {
		return errors.New("no se pudo cambiar el firewall: " + strings.Join(lines, " "))
	}
	return errors.New("no se pudo cambiar el firewall: " + err.Error())
}
