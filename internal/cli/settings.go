package cli

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/sysinfo"
)

const ramStep = 512

type settingsScreen struct {
	u        *ui
	old, set core.Settings
	hasWorld bool
	creating bool // el servidor aun no existe: no hay jugadores que perder
	save     func(core.Settings) tea.Cmd
	menu     menu

	pure      bool   // servidor solo de Bedrock
	noBedrock string // por que no pueden entrar los de Bedrock
}

func newSettings(u *ui, set core.Settings, hasWorld bool, save func(core.Settings) tea.Cmd) *settingsScreen {
	return &settingsScreen{u: u, old: set, set: set, hasWorld: hasWorld, save: save}
}

func (s *settingsScreen) title() string { return idioma.T("Ajustes") }
func (s *settingsScreen) help() []hint {
	return []hint{{"↑↓", idioma.T("moverse")}, {"←→", idioma.T("cambiar valor")}, {"Enter", idioma.T("editar")}, {"Esc", idioma.T("volver")}}
}

func yesNo(b bool) string { return map[bool]string{true: idioma.T("sí"), false: "no"}[b] }

func editName(u *ui, set *core.Settings) {
	u.push(newPrompt(u, idioma.T("Nombre"), idioma.T("Nombre del servidor (es el que verán tus amigos):"), set.Name, func(v string) (tea.Cmd, error) {
		next := *set
		next.Name = v
		if err := next.Validate(); err != nil {
			return nil, err
		}
		*set = next
		return nil, nil
	}))
}

func toggleRow(key, label string, v *bool) item {
	flip := func() { *v = !*v }
	return item{key: key, label: label, value: yesNo(*v), step: func(int) { flip() },
		enter: func() tea.Cmd { flip(); return nil }}
}

func nonPremiumRow(u *ui, set *core.Settings) item {
	return toggleRow("premium", idioma.T("Permitir no premium"), &set.NonPremium)
}

func (s *settingsScreen) optionRow(key, label string, opts []core.Option, v *string) item {
	return item{key: key, label: label, value: core.Label(opts, *v),
		step: func(dir int) {
			i := slices.IndexFunc(opts, func(o core.Option) bool { return o.Value == *v })
			*v = opts[(max(i, 0)+dir+len(opts))%len(opts)].Value
		},
		enter: func() tea.Cmd {
			s.u.push(newPicker(s.u, label, opts, *v, func(x string) { *v = x }))
			return nil
		}}
}

func (s *settingsScreen) numberRow(key, label, question string, v *int, step func(int)) item {
	return item{key: key, label: label, value: strconv.Itoa(*v), step: step, enter: func() tea.Cmd {
		s.u.push(newPrompt(s.u, label, question, strconv.Itoa(*v), func(text string) (tea.Cmd, error) {
			n, err := strconv.Atoi(text)
			if err != nil {
				return nil, errors.New(idioma.T("escribe solo números"))
			}
			old := *v
			*v = n
			if err := s.set.Validate(); err != nil {
				*v = old
				return nil, err
			}
			return nil, nil
		}))
		return nil
	}}
}

func (s *settingsScreen) rows() []item {
	most, _ := sysinfo.ServerRAM(sysinfo.MemoryMB())
	ram := s.numberRow("ram", "RAM", fmt.Sprintf(idioma.T("Memoria en MB, de 1024 a %d:"), most), &s.set.RAMMB, func(dir int) {
		s.set.RAMMB = min(max(1024, s.set.RAMMB/ramStep*ramStep+dir*ramStep), most)
	})
	ram.value = fmt.Sprintf(idioma.T("%.1f de %.1f GB  %s"), float64(s.set.RAMMB)/1024, float64(most)/1024, s.ramBar(most))

	modes, usual := core.Gamemodes, core.DefaultPort
	if s.pure {
		modes, usual = core.BedrockGamemodes, core.DefaultBedrockPort
	}
	items := []item{
		{key: "save", icon: s.u.th.Accent.Render("✓"), label: idioma.T("Guardar"), enter: s.trySave},
		{key: "name", label: idioma.T("Nombre"), value: s.set.Name, gap: true, enter: func() tea.Cmd { editName(s.u, &s.set); return nil }},
		{key: "motd", label: idioma.T("Mensaje"), value: motdValue(s.set.MOTD), enter: func() tea.Cmd {
			s.u.push(newPrompt(s.u, idioma.T("Mensaje"), idioma.T("Lo que se ve bajo el nombre en Multijugador. Colores con &a, &b, &6…; | separa las dos líneas. Vacío: el nombre."),
				strings.ReplaceAll(strings.ReplaceAll(s.set.MOTD, "§", "&"), "\n", "|"), func(v string) (tea.Cmd, error) {
					next := s.set
					next.MOTD = motdCode.ReplaceAllString(strings.ReplaceAll(v, "|", "\n"), "§$1")
					if err := next.Validate(); err != nil {
						return nil, err
					}
					s.set = next
					return nil, nil
				}))
			return nil
		}},
		s.optionRow("mode", idioma.T("Modo de juego"), modes, &s.set.Gamemode),
		s.optionRow("diff", idioma.T("Dificultad"), core.Difficulties, &s.set.Difficulty),
		s.numberRow("max", idioma.T("Máximo de jugadores"), idioma.T("Máximo de jugadores, de 1 a 200:"), &s.set.MaxPlayers,
			func(dir int) { s.set.MaxPlayers = min(max(1, s.set.MaxPlayers+dir), 200) }),
		toggleRow("pvp", "PvP", &s.set.PvP),
		toggleRow("fly", idioma.T("Permitir volar (mods)"), &s.set.Fly),
		s.numberRow("view", idioma.T("Distancia de visión"), idioma.T("En chunks, de 3 a 32. Lo normal es 10:"), &s.set.View, func(dir int) { s.set.View = min(max(3, s.set.View+dir), 32) }),
		nonPremiumRow(s.u, &s.set),
		s.bedrockRow(),
		toggleRow("white", "Whitelist", &s.set.Whitelist),
		ram,
		{key: "sleep", label: idioma.T(core.SaverTitle), value: core.SleepLabel(s.set.Sleep),
			step:  func(dir int) { s.set.Sleep = nextSleep(s.set.Sleep, dir) },
			enter: func() tea.Cmd { s.set.Sleep = nextSleep(s.set.Sleep, 1); return nil }},
		s.numberRow("port", idioma.T("Puerto"), fmt.Sprintf(idioma.T("Puerto, de 1024 a 65535 (lo normal es %d):"), usual), &s.set.Port, nil),
	}
	if s.set.Remote {
		items = slices.DeleteFunc(items, func(i item) bool { return i.key == "white" || i.key == "bedrock" })
	}
	if s.creating {
		items = slices.DeleteFunc(items, func(i item) bool { return i.key == "bedrock" }) // se elige despues
	}
	if !s.hasWorld {
		seed := s.set.Seed
		if seed == "" {
			seed = idioma.T("al azar")
		}
		items = append(items,
			item{key: "seed", label: idioma.T("Semilla"), value: seed, enter: func() tea.Cmd {
				s.u.push(newPrompt(s.u, idioma.T("Semilla"), idioma.T("Semilla del mundo (vacía para una al azar):"), s.set.Seed, func(v string) (tea.Cmd, error) {
					s.set.Seed = v
					return nil, s.set.Validate()
				}))
				return nil
			}},
			s.optionRow("type", idioma.T("Tipo de mundo"), core.WorldTypes, &s.set.WorldType))
	}
	if s.pure {
		items = slices.DeleteFunc(items, func(i item) bool {
			return slices.Contains([]string{"premium", "bedrock", "ram", "type", "motd", "fly", "view"}, i.key)
		})
	}
	return items
}

func nextSleep(now, dir int) int {
	all := core.SleepOptions
	return all[(max(slices.Index(all, now), 0)+dir+len(all))%len(all)]
}

var motdCode = regexp.MustCompile(`&([0-9a-fk-or])`)

func motdValue(m string) string {
	if m == "" {
		return idioma.T("el nombre")
	}
	return printable(strings.ReplaceAll(regexp.MustCompile(`§.`).ReplaceAllString(m, ""), "\n", " | "))
}

func (s *settingsScreen) bedrockRow() item {
	if s.noBedrock == "" {
		return toggleRow("bedrock", idioma.T(core.BedrockTitle), &s.set.Bedrock)
	}
	return item{key: "bedrock", label: idioma.T(core.BedrockTitle), value: "no",
		enter: func() tea.Cmd { return s.u.notify("Bedrock "+s.noBedrock, true) }}
}

func (s *settingsScreen) ramBar(most int) string {
	const cells = 16
	n := 0
	if most > 1024 {
		n = (s.set.RAMMB - 1024) * cells / (most - 1024)
	}
	n = min(max(n, 0), cells)
	out := ""
	for i := range cells {
		if i < n {
			out += "█"
		} else {
			out += "░"
		}
	}
	return out
}

func (s *settingsScreen) update(msg tea.Msg) tea.Cmd {
	s.menu.set(s.rows())
	return s.menu.update(msg)
}

func (s *settingsScreen) view(w, h int) string {
	s.menu.set(s.rows())
	note := ""
	switch i := s.menu.cursor; {
	case i >= len(s.menu.items):
	case s.menu.items[i].key == "premium" && s.set.NonPremium:
		note = "▲ " + idioma.T(core.NonPremiumWarning)
	case s.menu.items[i].key == "bedrock" && s.noBedrock != "":
		note = idioma.T("Para celulares, este servidor ") + s.noBedrock + "."
	case s.menu.items[i].key == "bedrock":
		note = idioma.T(core.BedrockShort) + ". " + idioma.T(core.BedrockAsk)
	case s.menu.items[i].key == "white":
		note = idioma.T("Con la whitelist solo entran los jugadores que tú añadas en Jugadores.")
	case s.menu.items[i].key == "sleep":
		note = idioma.T(core.SaverHelp) + ". " + idioma.T(core.SaverMore)
	case s.menu.items[i].key == "mode":
		note = idioma.T("El modo se aplica a quien entra por primera vez.")
	}
	if note == "" {
		return s.menu.view(s.u, w, h)
	}
	note = s.u.th.Gold.Render(wrap(note, w))
	return s.menu.view(s.u, w, h-height(note)-1) + "\n\n" + note
}

// back evita perder cambios sin guardar.
func (s *settingsScreen) back() bool {
	if s.set == s.old {
		return false
	}
	s.u.push(newDialog(s.u, idioma.T("Cambios sin guardar"), idioma.T("Has cambiado ajustes y no los has guardado."),
		item{label: idioma.T("Guardar"), enter: func() tea.Cmd { s.u.pop(); return s.trySave() }},
		item{label: idioma.T("Descartar"), enter: func() tea.Cmd { s.u.pop(); s.u.pop(); return nil }},
		item{label: idioma.T("Seguir editando"), enter: func() tea.Cmd { s.u.pop(); return nil }}))
	return true
}

func (s *settingsScreen) trySave() tea.Cmd {
	if err := s.set.Validate(); err != nil {
		return s.u.fail(err)
	}
	if s.set == s.old {
		s.u.pop()
		return nil
	}
	if s.hasWorld && !s.creating && s.set.NonPremium != s.old.NonPremium {
		s.u.push(newDialog(s.u, idioma.T("Cambiar cuentas"),
			idioma.T("Al cambiar entre premium y no premium, los jugadores pueden perder su inventario y su posición. Antes se guarda una copia del mundo."),
			item{label: idioma.T("No cambiar nada"), enter: func() tea.Cmd { s.u.pop(); return nil }},
			item{label: idioma.T("Hacer la copia y guardar"), enter: func() tea.Cmd { s.u.pop(); return s.save(s.set) }}))
		return nil
	}
	return s.save(s.set)
}
