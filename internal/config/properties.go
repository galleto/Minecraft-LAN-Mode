// Package config lee y escribe los archivos de configuracion de Minecraft.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// ReadProperties lee un archivo .properties; si no existe devuelve un mapa vacio.
func ReadProperties(path string) (map[string]string, error) {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(b)) {
		if k, v, ok := splitLine(line); ok {
			out[k] = unescape(v)
		}
	}
	return out, nil
}

// UpdateProperties cambia solo las claves de set y conserva todo lo demas.
func UpdateProperties(path string, set map[string]string) error {
	return updateProperties(path, set, escape)
}

// UpdateRawProperties es para Bedrock, que no entiende los codigos \uXXXX.
func UpdateRawProperties(path string, set map[string]string) error {
	return updateProperties(path, set, func(s string) string { return s })
}

func updateProperties(path string, set map[string]string, escape func(string) string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var out []string
	done := map[string]bool{}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimRight(line, "\r\n")
		if k, _, ok := splitLine(line); ok {
			if v, change := set[k]; change {
				line = k + "=" + escape(v)
				done[k] = true
			}
		}
		out = append(out, line)
	}
	var missing []string
	for k, v := range set {
		if !done[k] {
			missing = append(missing, k+"="+escape(v))
		}
	}
	slices.Sort(missing)
	out = append(out, missing...)
	return WriteAtomic(path, []byte(strings.Join(out, "\n")+"\n"))
}

func splitLine(line string) (k, v string, ok bool) {
	line = strings.TrimRight(line, "\r\n")
	if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") || strings.HasPrefix(t, "!") {
		return "", "", false
	}
	k, v, ok = strings.Cut(line, "=")
	return strings.TrimSpace(k), strings.TrimLeft(v, " \t"), ok
}

// WriteAtomic evita dejar un archivo a medias si la app se cierra al escribir.
func WriteAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// escape usa \uXXXX para los acentos: lo entienden todas las versiones.
func escape(s string) string {
	var b strings.Builder
	for i, u := range utf16.Encode([]rune(s)) {
		switch {
		case u == '\\':
			b.WriteString(`\\`)
		case u == '\n':
			b.WriteString(`\n`)
		case u == ' ' && i == 0:
			b.WriteString(`\ `)
		case u < 32 || u > 126:
			fmt.Fprintf(&b, `\u%04x`, u)
		default:
			b.WriteByte(byte(u))
		}
	}
	return b.String()
}

func unescape(s string) string {
	var u []uint16
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		if c == '\\' && i+1 < len(r) {
			i++
			switch c = r[i]; c {
			case 'n':
				c = '\n'
			case 't':
				c = '\t'
			case 'r':
				c = '\r'
			case 'f':
				c = '\f'
			case 'u':
				if i+4 < len(r) {
					if n, err := strconv.ParseUint(string(r[i+1:i+5]), 16, 16); err == nil {
						u = append(u, uint16(n))
						i += 4
						continue
					}
				}
			}
		}
		u = append(u, utf16.Encode([]rune{c})...)
	}
	return string(utf16.Decode(u))
}

// EULAURL es el acuerdo que el usuario debe aceptar de forma explicita.
const EULAURL = "https://aka.ms/MinecraftEULA"

func EULAAccepted(dir string) bool {
	p, err := ReadProperties(filepath.Join(dir, "eula.txt"))
	return err == nil && strings.EqualFold(p["eula"], "true")
}

// AcceptEULA solo debe llamarse cuando el usuario la haya aceptado.
func AcceptEULA(dir string) error {
	return WriteAtomic(filepath.Join(dir, "eula.txt"), []byte("# "+EULAURL+"\neula=true\n"))
}
