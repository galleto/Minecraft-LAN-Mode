package core

import (
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
)

// FirewallTarget es lo que el firewall tiene que dejar pasar para este servidor.
func (s *Server) FirewallTarget() firewall.Target {
	s.mu.Lock()
	t := firewall.Target{Port: s.port, Bedrock: s.bedrock, Java: s.java}
	s.mu.Unlock()
	t.Subnet, t.Iface = lan.Main()
	return t
}

// CheckFirewall mira si los amigos pueden entrar. Puede tardar unos segundos. Tras
// abrir el puerto desde la app, un firewall que no deja ver sus reglas se da por bueno.
func (s *Server) CheckFirewall() firewall.Report {
	t := s.FirewallTarget()
	r := firewall.Check(t)
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.State == firewall.Unknown && s.profile.Firewall == t.Port && (t.Bedrock == 0 || s.profile.BedrockFirewall == t.Bedrock) {
		r.State = firewall.Open
	}
	return r
}

// FirewallText explica el problema; vacio si no hay ninguno.
func FirewallText(r firewall.Report) string {
	switch {
	case r.State == firewall.Blocked:
		return idioma.T("El ") + firewallName(r) + idioma.T(" de este equipo no deja entrar a tus amigos.")
	case r.State == firewall.Unknown && r.Name != "":
		return idioma.T("Este equipo usa el ") + firewallName(r) + idioma.T(". Si tus amigos no pueden entrar, permite el servidor.")
	}
	return ""
}

func firewallName(r firewall.Report) string {
	if r.Name == "ufw" || r.Name == "firewalld" {
		return "firewall (" + r.Name + ")"
	}
	return idioma.T(r.Name)
}

const FirewallAsk = "Se abrirá solo lo que usa este servidor y solo para tu red local. No se toca el router ni queda nada abierto a internet. El sistema te pedirá permiso de administrador."

// AllowFirewall abre el puerto; el sistema pide el permiso en su propia ventana.
func (s *Server) AllowFirewall() error {
	if err := firewall.Allow(s.FirewallTarget()); err != nil {
		return err
	}
	return s.FirewallAllowed()
}

// FirewallAllowed recuerda que el puerto actual ya esta abierto.
func (s *Server) FirewallAllowed() error {
	s.mu.Lock()
	p := s.profile
	p.Firewall, p.BedrockFirewall = s.port, s.bedrock
	s.mu.Unlock()
	return s.saveProfile(p)
}
