package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/sysinfo"
)

const ramStep = 512

type settingsScreen struct {
	u        *ui
	old, set core.Settings
	hasWorld bool
	creating bool // el servidor aun no existe: no hay jugadores que perder
	save     func(core.Settings) tea.Cmd
	menu     menu
}

func newSettings(u *ui, set core.Settings, hasWorld bool, save func(core.Settings) tea.Cmd) *settingsScreen {
	return &settingsScreen{u: u, old: set, set: set, hasWorld: hasWorld, save: save}
}

func (s *settingsScreen) title() string { return "Ajustes" }
func (s *settingsScreen) help() []hint {
	return []hint{{"↑↓", "moverse"}, {"←→", "cambiar valor"}, {"Enter", "editar"}, {"Esc", "volver"}}
}

func yesNo(b bool) string { return map[bool]string{true: "sí", false: "no"}[b] }

func editName(u *ui, set *core.Settings) {
	u.push(newPrompt(u, "Nombre", "Nombre del servidor (es el que verán tus amigos):", set.Name, func(v string) (tea.Cmd, error) {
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
	return toggleRow("premium", "Permitir no premium", &set.NonPremium)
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
				return nil, errors.New("escribe solo números")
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
	ram := s.numberRow("ram", "RAM", fmt.Sprintf("Memoria en MB, de 1024 a %d:", most), &s.set.RAMMB, func(dir int) {
		s.set.RAMMB = min(max(1024, s.set.RAMMB/ramStep*ramStep+dir*ramStep), most)
	})
	ram.value = fmt.Sprintf("%.1f de %.1f GB  %s", float64(s.set.RAMMB)/1024, float64(most)/1024, s.ramBar(most))

	items := []item{
		{key: "save", icon: s.u.th.Accent.Render("✓"), label: "Guardar", enter: s.trySave},
		{key: "name", label: "Nombre", value: s.set.Name, gap: true, enter: func() tea.Cmd { editName(s.u, &s.set); return nil }},
		s.optionRow("mode", "Modo de juego", core.Gamemodes, &s.set.Gamemode),
		s.optionRow("diff", "Dificultad", core.Difficulties, &s.set.Difficulty),
		s.numberRow("max", "Máximo de jugadores", "Máximo de jugadores, de 1 a 200:", &s.set.MaxPlayers,
			func(dir int) { s.set.MaxPlayers = min(max(1, s.set.MaxPlayers+dir), 200) }),
		toggleRow("pvp", "PvP", &s.set.PvP),
		nonPremiumRow(s.u, &s.set),
		toggleRow("white", "Whitelist", &s.set.Whitelist),
		ram,
		s.numberRow("port", "Puerto", "Puerto, de 1024 a 65535 (lo normal es 25565):", &s.set.Port, nil),
	}
	if !s.hasWorld {
		seed := s.set.Seed
		if seed == "" {
			seed = "al azar"
		}
		items = append(items,
			item{key: "seed", label: "Semilla", value: seed, enter: func() tea.Cmd {
				s.u.push(newPrompt(s.u, "Semilla", "Semilla del mundo (vacía para una al azar):", s.set.Seed, func(v string) (tea.Cmd, error) {
					s.set.Seed = v
					return nil, s.set.Validate()
				}))
				return nil
			}},
			s.optionRow("type", "Tipo de mundo", core.WorldTypes, &s.set.WorldType))
	}
	return items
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
		note = "▲ " + core.NonPremiumWarning
	case s.menu.items[i].key == "white":
		note = "Con la whitelist solo entran los jugadores que tú añadas en Jugadores."
	case s.menu.items[i].key == "mode":
		note = "El modo se aplica a quien entra por primera vez."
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
	s.u.push(newDialog(s.u, "Cambios sin guardar", "Has cambiado ajustes y no los has guardado.",
		item{label: "Guardar", enter: func() tea.Cmd { s.u.pop(); return s.trySave() }},
		item{label: "Descartar", enter: func() tea.Cmd { s.u.pop(); s.u.pop(); return nil }},
		item{label: "Seguir editando", enter: func() tea.Cmd { s.u.pop(); return nil }}))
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
		s.u.push(newDialog(s.u, "Cambiar cuentas",
			"Al cambiar entre premium y no premium, los jugadores pueden perder su inventario y su posición. Antes se guarda una copia del mundo.",
			item{label: "No cambiar nada", enter: func() tea.Cmd { s.u.pop(); return nil }},
			item{label: "Hacer la copia y guardar", enter: func() tea.Cmd { s.u.pop(); return s.save(s.set) }}))
		return nil
	}
	return s.save(s.set)
}
