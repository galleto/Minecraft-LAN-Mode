package firewall

import (
	"path/filepath"
	"strings"
)

// Reglas del firewall de Windows. No depende del sistema para poder probarla.

const allProfiles = 0x7fffffff

type winPolicy struct {
	on       bool // algun perfil en uso tiene el firewall encendido
	blockAll bool // "bloquear todas las conexiones entrantes"
	open     bool // sin una regla, deja entrar
	profiles int  // perfiles en uso
}

type winRule struct {
	inbound, allow, enabled bool
	protocol                int // 6 es TCP, 17 UDP y 256, cualquiera
	profiles                int
	program                 string // vacio: todos
	service, pkg            string // solo vale para un servicio o app de la tienda
	ports, remote           string
}

// windowsState: una regla que bloquea gana siempre a las que permiten.
func windowsState(p winPolicy, rules []winRule, t Target) State {
	return t.every(func(h hole) State { return windowsHole(p, rules, t, h) })
}

func (h hole) number() int {
	if h.proto == "udp" {
		return 17
	}
	return 6
}

func windowsHole(p winPolicy, rules []winRule, t Target, h hole) State {
	if !p.on {
		return Open
	}
	if p.blockAll {
		return Blocked
	}
	allow := p.open
	for _, r := range rules {
		if !r.inbound || !r.enabled || r.profiles&p.profiles == 0 || r.protocol != h.number() && r.protocol != 256 ||
			r.service != "" || r.pkg != "" || r.program != "" && !strings.EqualFold(r.program, t.Java) {
			continue
		}
		ports := strings.ReplaceAll(r.ports, " ", "")
		if ports != "" && ports != "*" && !portIn(ports, h.port) {
			continue
		}
		if !r.allow {
			return Blocked
		}
		if r.remote == "" || r.remote == "*" || strings.Contains(strings.ToLower(r.remote), "localsubnet") {
			allow = true
		}
	}
	if allow {
		return Open
	}
	return Blocked
}

// longPath cambia rutas cortas, como C:\Users\RUNNER~1, por las completas: el firewall
// de Windows rechaza las cortas. Si no se puede, devuelve la misma.
func longPath(p string) string {
	if full, err := filepath.EvalSymlinks(p); err == nil {
		return full
	}
	return p
}
