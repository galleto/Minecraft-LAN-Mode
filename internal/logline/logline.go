// Package logline prepara las lineas de consola para mostrarlas.
package logline

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type Level int

const (
	Info Level = iota
	Warn
	Error
	Chat   // lo que escribe un jugador
	Detail // lineas sin hora, como el detalle de un error
)

type Line struct {
	Hour, Text string
	Level      Level
}

// Clean quita codigos de control: un jugador podria mandarlos por el chat.
func Clean(l string) string {
	l = strings.ReplaceAll(ansi.Strip(l), "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r < 32 || r >= 127 && r < 160 {
			return -1
		}
		return r
	}, l)
}

var lineRE = regexp.MustCompile(`^(\[[^\]]*\](?: \[[^\]]*\]){0,2}): (.*)$`)

// Bedrock escribe "[2026-12-30 14:15:04:708 INFO] Server started."
var (
	bedrockRE = regexp.MustCompile(`^\[\d{4}-\d\d-\d\d (\d\d:\d\d:\d\d):\d{3} ([A-Z]+)\] (.*)$`)
	colorRE   = regexp.MustCompile(`§.`)
)

// Parse limpia una linea y separa la hora del texto.
func Parse(raw string) Line {
	l := Clean(raw)
	if m := bedrockRE.FindStringSubmatch(l); m != nil {
		out := Line{Hour: m[1], Text: colorRE.ReplaceAllString(m[3], "")}
		switch m[2] {
		case "ERROR":
			out.Level = Error
		case "WARN":
			out.Level = Warn
		}
		return out
	}
	m := lineRE.FindStringSubmatch(l)
	if m == nil {
		return Line{Text: l, Level: Detail}
	}
	prefix, out := m[1], Line{Text: strings.TrimPrefix(m[2], "System chat: ")}
	if i := strings.IndexByte(prefix, ']'); i > 0 {
		out.Hour = strings.TrimSuffix(prefix[1:i], " INFO")
	}
	switch {
	case strings.Contains(prefix, "ERROR") || strings.Contains(prefix, "FATAL"):
		out.Level = Error
	case strings.Contains(prefix, "WARN"):
		out.Level = Warn
	case strings.HasPrefix(out.Text, "<"):
		out.Level = Chat
	}
	return out
}
