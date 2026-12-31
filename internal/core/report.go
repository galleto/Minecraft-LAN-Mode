package core

import (
	"fmt"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/sysinfo"
	"github.com/galleto/CraftEnCasa/internal/version"
)

// Un reporte es un texto que el usuario lee y manda si quiere: la app no envia nada.

const (
	ReportHelp = "La app no envía nada sola: revisa el texto y mándalo tú. Ya lleva quitados tu usuario, las direcciones IP, los nombres de los jugadores y el chat."
	issuesURL  = "https://github.com/galleto/CraftEnCasa/issues/new"

	reportLines = 80
	maxIssueURL = 7000 // GitHub y los navegadores cortan las direcciones muy largas
)

var (
	ipRE    = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	farRE   = regexp.MustCompile(`(?i)\b(?:[a-z2-7]{16}\.)?[0-9a-f-]+\.sslip\.io\b`)
	ip6RE   = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){3,7}[0-9a-f]{0,4}|\bfe80:[0-9a-f:]+`)
	idRE    = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b`)
	mailRE  = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.]+`)
	enterRE = regexp.MustCompile(`(?:^|\s)(\.?[A-Za-z0-9_]{1,16})(?: (?:joined|left) the game|\[/| lost connection:)|Disconnecting (?:\S*GameProfile\S*name=)?(\.?[A-Za-z0-9_]{1,16})[ ,]|UUID of player (\.?[A-Za-z0-9_]{1,16}) is|Player (?:dis)?connected: (.+?), xuid`)
)

// Report describe un problema. s puede ser nil si no es de un servidor.
func (a *App) Report(s *Server, what string) string {
	var b strings.Builder
	if what = strings.TrimSpace(what); what == "" {
		what = idioma.T("(cuenta aquí qué hacías y qué pasó)")
	}
	fmt.Fprintf(&b, idioma.T("**Qué pasó**\n%s\n\n**Equipo**\n- CraftEnCasa %s\n- %s %s, %d núcleos, %.1f GB de RAM\n"),
		what, version.Version, runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), float64(sysinfo.MemoryMB())/1024)
	var names []string
	if s != nil {
		v := s.Snapshot()
		fmt.Fprintf(&b, idioma.T("\n**Servidor**\n- %s %s, %s\n"), v.Provider, v.Version, strings.ToLower(v.State.String()))
		if set, err := s.Settings(); err == nil {
			fmt.Fprintf(&b, idioma.T("- RAM %d MB, Bedrock: %v, no premium: %v\n"), set.RAMMB, set.Bedrock, set.NonPremium)
			names = append(names, set.Name)
		}
		if v.Err != nil {
			fmt.Fprintf(&b, "- Error: %s\n", v.Err)
		}
		for i, x := range s.Addons() {
			if i == 40 {
				b.WriteString("- …\n")
				break
			}
			off := ""
			if !x.On {
				off = idioma.T(" (apagado)")
			}
			fmt.Fprintf(&b, "- %s %s%s\n", x.Title, x.Version, off)
		}
		lines, _ := s.LogSince(0)
		names = append(names, v.Players...)
		for _, l := range lines { // tambien los que ya salieron
			for _, m := range enterRE.FindAllStringSubmatch(logline.Clean(l), -1) {
				names = append(names, m[1:]...)
			}
		}
		var last []string
		for _, l := range lines {
			if x := logline.Parse(l); x.Level != logline.Chat && !strings.Contains(x.Text, "issued server command") {
				last = append(last, logline.Clean(l))
			}
		}
		if last = last[max(0, len(last)-reportLines):]; len(last) > 0 {
			fmt.Fprintf(&b, idioma.T("\n**Últimas líneas de la consola**\n```\n%s\n```\n"), strings.ReplaceAll(strings.Join(last, "\n"), "```", "'''"))
		}
	}
	return a.anonymous(b.String(), names)
}

// anonymous quita lo que dice quien es o donde esta alguien.
func (a *App) anonymous(text string, names []string) string {
	if home, err := os.UserHomeDir(); err == nil && len(home) > 3 {
		text = strings.ReplaceAll(text, home, "~")
		text = strings.ReplaceAll(text, filepath.ToSlash(home), "~")
	}
	if u, err := user.Current(); err == nil {
		names = append(names, u.Username[strings.LastIndex(u.Username, `\`)+1:])
	}
	if host, err := os.Hostname(); err == nil {
		names = append(names, host)
	}
	text = idRE.ReplaceAllString(text, "(id)")
	text = mailRE.ReplaceAllString(text, "(correo)")
	text = ipRE.ReplaceAllStringFunc(text, func(ip string) string {
		if ip == "0.0.0.0" || ip == "127.0.0.1" {
			return ip
		}
		return "(ip)"
	})
	text = farRE.ReplaceAllString(text, idioma.T("(dirección)"))
	text = ip6RE.ReplaceAllString(text, "(ip)")
	slices.SortFunc(names, func(x, y string) int { return len(y) - len(x) }) // primero los largos
	for _, n := range slices.Compact(names) {
		if len(n) < 3 || n == "CraftEnCasa" || n == DefaultSettings().Name || n == "root" {
			continue
		}
		// Solo palabras enteras: un jugador "Java" no debe romper el resto.
		re := regexp.MustCompile(`(^|[^\pL\pN_])` + regexp.QuoteMeta(n) + `($|[^\pL\pN_])`)
		for range 2 { // dos seguidos comparten el separador
			text = re.ReplaceAllString(text, "${1}(nombre)${2}")
		}
	}
	return text
}

// IssueURL abre GitHub con el reporte ya escrito. Si no cabe, quita las lineas mas viejas
// de la consola.
func IssueURL(report string) string {
	link := func(body string) string {
		return issuesURL + "?" + url.Values{"title": {idioma.T("Reporte: ")}, "body": {body}}.Encode()
	}
	head, log, ok := strings.Cut(report, "```\n")
	for ok && len(link(head+"```\n"+log)) > maxIssueURL {
		_, rest, more := strings.Cut(log, "\n")
		if !more {
			break
		}
		log = rest
	}
	body := report
	if ok {
		body = head + "```\n" + log
	}
	for r := []rune(body); len(link(body)) > maxIssueURL; body = string(r) {
		r = r[:len(r)*9/10]
	}
	return link(body)
}
