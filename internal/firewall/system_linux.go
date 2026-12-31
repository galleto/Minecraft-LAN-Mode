package firewall

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

func hasUFW() bool {
	b, err := os.ReadFile("/etc/ufw/ufw.conf")
	return err == nil && regexp.MustCompile(`(?mi)^\s*ENABLED\s*=\s*"?yes`).Match(b)
}

var zoneRE = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// firewalldZone devuelve la zona de la red; ok es false si firewalld no esta activo.
func firewalldZone(ctx context.Context, iface string) (zone string, ok bool) {
	out, err := exec.CommandContext(ctx, "firewall-cmd", "--state").Output()
	if err != nil || strings.TrimSpace(string(out)) != "running" {
		return "", false
	}
	out, err = exec.CommandContext(ctx, "firewall-cmd", "--get-zone-of-interface="+iface).Output()
	if z := strings.TrimSpace(string(out)); err == nil && zoneRE.MatchString(z) {
		return z, true
	}
	return "", true // la predeterminada
}

func check(ctx context.Context, t Target) Report {
	if hasUFW() {
		rules, err := os.ReadFile("/etc/ufw/user.rules")
		if err != nil { // en Ubuntu solo los puede leer el administrador
			return Report{Unknown, "ufw"}
		}
		defaults, _ := os.ReadFile("/etc/default/ufw")
		return Report{ufwState(string(rules), string(defaults), t), "ufw"}
	}
	if zone, ok := firewalldZone(ctx, t.Iface); ok {
		args := []string{"--list-all"}
		if zone != "" {
			args = append(args, "--zone="+zone)
		}
		out, err := exec.CommandContext(ctx, "firewall-cmd", args...).Output()
		if err != nil {
			return Report{Unknown, "firewalld"}
		}
		return Report{firewalldState(string(out), t), "firewalld"}
	}
	return Report{}
}

// Command es la orden que abre el puerto, para ejecutarla con sudo.
func Command(t Target) ([]string, error) {
	if t.Subnet == "" {
		return nil, errors.New(idioma.T("conecta este equipo al WiFi o por cable y vuelve a intentarlo"))
	}
	if hasUFW() {
		return ufwAllow(t), nil
	}
	if zone, ok := firewalldZone(context.Background(), t.Iface); ok {
		return firewalldAllow(t, zone), nil
	}
	return nil, errors.New(idioma.T("no se reconoce el firewall de este equipo"))
}

func elevated(t Target) ([]string, error) {
	argv, err := Command(t)
	if err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return nil, errors.New(idioma.T("falta pkexec para pedir permiso; escribe en una terminal: ") + Shell(t))
	}
	return append([]string{"pkexec"}, argv...), nil
}

func denied(err error, _ string) bool {
	var e *exec.ExitError
	return errors.As(err, &e) && (e.ExitCode() == 126 || e.ExitCode() == 127)
}
