package cli

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

type theme struct {
	accent, gold, red, info, dim, dirt color.Color

	Accent, Gold, Red, Info, Dim, Bold, Selected, Key lipgloss.Style
}

func newTheme(dark bool) theme {
	pick := func(light, onDark string) color.Color {
		return lipgloss.LightDark(dark)(lipgloss.Color(light), lipgloss.Color(onDark))
	}
	t := theme{
		accent: pick("#2F7D1F", "#7CD06A"),
		gold:   pick("#8A5A00", "#F2C14E"),
		red:    pick("#B3261E", "#FF7A6B"),
		info:   pick("#0B6A8F", "#6FC3DF"),
		dim:    pick("#5F665C", "#939C90"),
		dirt:   pick("#7A5230", "#B98457"),
	}
	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	t.Accent, t.Gold, t.Red, t.Info, t.Dim = fg(t.accent), fg(t.gold), fg(t.red), fg(t.info), fg(t.dim)
	t.Bold = lipgloss.NewStyle().Bold(true)
	t.Selected = fg(t.accent).Bold(true)
	t.Key = lipgloss.NewStyle().Bold(true)
	return t
}

// Toda la interfaz se dibuja con simbolos de una celda. En terminales sin esos
// simbolos, plain cambia cada uno por un equivalente ASCII del mismo ancho.
var asciiTable = map[rune]string{
	'●': "*", '○': "o", '◐': "~", '◓': "~", '◑': "~", '◒': "~", '❯': ">", '›': ">", '✓': "+", '✗': "x", '▲': "!",
	'↑': "^", '↓': "v", '←': "<", '→': ">", '·': "-", '…': ".", '–': "-", '—': "-", '«': "\"", '»': "\"",
	'╭': "+", '╮': "+", '╰': "+", '╯': "+", '─': "-", '│': "|", '█': "#", '░': ".", '▌': "#", '▀': "#", '▄': "#",
	'á': "a", 'é': "e", 'í': "i", 'ó': "o", 'ú': "u", 'ü': "u", 'ñ': "n",
	'Á': "A", 'É': "E", 'Í': "I", 'Ó': "O", 'Ú': "U", 'Ü': "U", 'Ñ': "N", '¿': "?", '¡': "!",
}

func plain(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 {
			b.WriteRune(r)
		} else if a, ok := asciiTable[r]; ok {
			b.WriteString(a)
		} else {
			b.WriteString(strings.Repeat("?", lipgloss.Width(string(r))))
		}
	}
	return b.String()
}

var (
	spinFrames  = []string{"◐", "◓", "◑", "◒"}
	spinFramesA = []string{"|", "/", "-", "\\"}
)

// Letras de 5 filas para el logo; cada fila es una cadena por letra.
var font = map[rune][5]string{
	'A': {"###", "#.#", "###", "#.#", "#.#"}, 'C': {"###", "#..", "#..", "#..", "###"},
	'D': {"##.", "#.#", "#.#", "#.#", "##."}, 'E': {"###", "#..", "##.", "#..", "###"},
	'F': {"###", "#..", "##.", "#..", "#.."}, 'I': {"###", ".#.", ".#.", ".#.", "###"},
	'L': {"#..", "#..", "#..", "#..", "###"}, 'M': {"#...#", "##.##", "#.#.#", "#...#", "#...#"},
	'N': {"#..#", "##.#", "#.##", "#..#", "#..#"}, 'O': {"###", "#.#", "#.#", "#.#", "###"},
	'S': {"###", "#..", "###", "..#", "###"}, 'R': {"##.", "#.#", "##.", "#.#", "#.#"}, 'T': {"###", ".#.", ".#.", ".#.", ".#."},
	' ': {"..", "..", "..", "..", ".."},
}

func bitmap(word string) [6]string {
	var rows [6]string // la sexta, vacia, completa la ultima pareja de medias filas
	for _, r := range word {
		for i, bits := range font[r] {
			rows[i] += bits + "."
		}
	}
	rows[5] = strings.Repeat(".", len(rows[0]))
	return rows
}

// bigLogo usa dos celdas por punto: es mas legible, pero necesita mas sitio.
func (t theme) bigLogo(word string) string {
	rows := bitmap(word)
	var out []string
	for i, r := range rows[:5] {
		st := t.Accent
		if i > 2 {
			st = lipgloss.NewStyle().Foreground(t.dirt)
		}
		out = append(out, st.Render(strings.NewReplacer("#", "██", ".", "  ").Replace(strings.TrimSuffix(r, "."))))
	}
	return strings.Join(out, "\n")
}

// logo dibuja la palabra con hierba arriba y tierra abajo.
func (t theme) logo(word string, ascii bool) string {
	rows := bitmap(word)
	var out []string
	if ascii {
		for i, r := range rows[:5] {
			st := t.Accent
			if i > 2 {
				st = lipgloss.NewStyle().Foreground(t.dirt)
			}
			out = append(out, st.Render(strings.ReplaceAll(r, ".", " ")))
		}
		return strings.Join(out, "\n")
	}
	for i := 0; i < 6; i += 2 {
		var b strings.Builder
		for x := range rows[i] {
			switch up, down := rows[i][x] == '#', rows[i+1][x] == '#'; {
			case up && down:
				b.WriteString("█")
			case up:
				b.WriteString("▀")
			case down:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		st := t.Accent
		if i == 4 {
			st = lipgloss.NewStyle().Foreground(t.dirt)
		}
		out = append(out, st.Render(b.String()))
	}
	return strings.Join(out, "\n")
}
