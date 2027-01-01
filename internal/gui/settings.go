package gui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/sysinfo"
)

// form crea los controles de los ajustes; los comparten Ajustes y Nuevo servidor.
type form struct {
	set     *core.Settings
	enabled bool
	changed func()
	pure    bool // servidor solo de Bedrock
}

// setting es una fila: nombre y explicacion a la izquierda, control a la derecha.
func setting(title, help string, control fyne.CanvasObject) fyne.CanvasObject {
	text := vbox(1, newLine(title, 14, colText, true))
	if help != "" {
		text.Add(newLine(help, 12, colDim, false))
	}
	return container.NewBorder(nil, nil, nil, centerV(control), pad(centerV(text), 0, 0))
}

func (f form) toggle(v *bool) *toggle {
	t := newToggle(*v, func(on bool) { *v = on; f.changed() })
	t.off = !f.enabled
	return t
}

func (f form) options(opts []core.Option, v *string) fyne.CanvasObject {
	var labels []string
	for _, o := range opts {
		labels = append(labels, idioma.T(o.Label))
	}
	at := slices.IndexFunc(opts, func(o core.Option) bool { return o.Value == *v })
	return newSegments(labels, at, f.enabled, func(i int) { *v = opts[i].Value; f.changed() })
}

func (f form) entry(width float32, text, placeholder string, changed func(string)) fyne.CanvasObject {
	e := widget.NewEntry()
	e.SetPlaceHolder(placeholder)
	e.SetText(text)
	e.OnChanged = func(s string) { changed(s); f.changed() }
	if !f.enabled {
		e.Disable()
	}
	return fixedWidth(width, e)
}

func (f form) number(width float32, v *int) fyne.CanvasObject {
	return f.entry(width, strconv.Itoa(*v), "", func(s string) {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			n = -1 // Validate lo rechaza y explica el rango
		}
		*v = n
	})
}

func (f form) name() fyne.CanvasObject {
	return setting(idioma.T("Nombre"), idioma.T("Es el que verán tus amigos"), f.entry(300, f.set.Name, "", func(s string) { f.set.Name = s }))
}

func (f form) nonPremium() fyne.CanvasObject {
	help := idioma.T("Pueden entrar jugadores sin cuenta comprada")
	if f.set.Remote {
		help += idioma.T(". Cada uno con una dirección solo suya")
	}
	return setting(idioma.T("Permitir no premium"), help, f.toggle(&f.set.NonPremium))
}

func (f form) game() []fyne.CanvasObject {
	modes := core.Gamemodes
	if f.pure {
		modes = core.BedrockGamemodes
	}
	list := []fyne.CanvasObject{
		setting(idioma.T("Modo de juego"), idioma.T("Para quien entra por primera vez"), f.options(modes, &f.set.Gamemode)),
		setting(idioma.T("Dificultad"), "", f.options(core.Difficulties, &f.set.Difficulty)),
		setting("PvP", idioma.T("Los jugadores pueden atacarse"), f.toggle(&f.set.PvP)),
		setting(idioma.T("Máximo de jugadores"), "", f.number(90, &f.set.MaxPlayers)),
	}
	if !f.pure {
		list = append(list, setting(idioma.T("Permitir volar"), idioma.T("Actívalo si un mod o plugin hace volar: si no, el servidor expulsa"), f.toggle(&f.set.Fly)),
			setting(idioma.T("Distancia de visión"), idioma.T("En chunks, de 3 a 32. Menos es más fluido; lo normal es 10"), f.number(90, &f.set.View)))
	}
	return list
}

func (f form) world() []fyne.CanvasObject {
	seed := setting(idioma.T("Semilla"), idioma.T("Vacía para una al azar"), f.entry(300, f.set.Seed, idioma.T("al azar"), func(s string) { f.set.Seed = strings.TrimSpace(s) }))
	if f.pure {
		return []fyne.CanvasObject{seed}
	}
	types := core.WorldTypes
	if now := f.set.WorldType; !slices.ContainsFunc(types, func(o core.Option) bool { return o.Value == now }) {
		types = append(slices.Clone(types), core.Option{Value: now, Label: "El del modpack"})
	}
	return []fyne.CanvasObject{seed, setting(idioma.T("Tipo de mundo"), "", f.options(types, &f.set.WorldType))}
}

// access: el servidor de Bedrock usa la memoria que necesita, sin limite que elegir.
func (f form) access() []fyne.CanvasObject {
	if f.pure {
		return []fyne.CanvasObject{f.whitelist(), f.port()}
	}
	return []fyne.CanvasObject{f.ram(), f.whitelist(), f.port()}
}

func (f form) whitelist() fyne.CanvasObject {
	if f.set.Remote {
		return setting("Whitelist", idioma.T(core.FarAdded), vbox(0))
	}
	return setting("Whitelist", idioma.T("Solo entran los jugadores que tú añadas"), f.toggle(&f.set.Whitelist))
}

// saver es cuanto espera sin nadie antes de dormirse.
func (f form) saver() fyne.CanvasObject {
	opts := core.SleepOptions
	if !slices.Contains(opts, f.set.Sleep) {
		opts = append(slices.Clone(opts), f.set.Sleep)
	}
	var labels []string
	for _, m := range opts {
		labels = append(labels, core.SleepLabel(m))
	}
	pick := newSegments(labels, slices.Index(opts, f.set.Sleep), f.enabled, func(i int) { f.set.Sleep = opts[i]; f.changed() })
	return vbox(4, setting(idioma.T(core.SaverTitle), idioma.T(core.SaverHelp), pick), hint(idioma.T(core.SaverMore)))
}

func (f form) port() fyne.CanvasObject {
	usual := core.DefaultPort
	if f.pure {
		usual = core.DefaultBedrockPort
	}
	return setting(idioma.T("Puerto"), fmt.Sprintf(idioma.T("Lo normal es %d"), usual), f.number(110, &f.set.Port))
}

func (f form) ram() fyne.CanvasObject {
	total := sysinfo.MemoryMB()
	most, advised := sysinfo.ServerRAM(total)
	most = max(most, f.set.RAMMB)
	value := tag("", 18, colGreen, true)
	show := func() { value.set(gigas(f.set.RAMMB), colGreen) }
	show()
	s := widget.NewSlider(1024, float64(most))
	s.Step = 512
	s.SetValue(float64(f.set.RAMMB))
	s.OnChanged = func(v float64) { f.set.RAMMB = int(v); show(); f.changed() }
	if !f.enabled {
		s.Disable()
	}
	return vbox(6, setting(idioma.T("Memoria RAM"), fmt.Sprintf(idioma.T("Recomendado: %s. Este equipo tiene %s"), gigas(advised), gigas(total)), value), s)
}

type settingsTab struct {
	p          *serverPage
	root       *fyne.Container
	saved, now core.Settings
	bar        *fyne.Container
	status     *line
	save       *widget.Button
	preview    *preview
}

func newSettingsTab(p *serverPage) *settingsTab {
	t := &settingsTab{p: p, root: container.NewStack(), preview: newPreview()}
	t.load()
	return t
}

func (t *settingsTab) dirty() bool { return t.now != t.saved }

// load relee los ajustes sin perder lo que se este editando.
func (t *settingsTab) load() {
	set, err := t.p.srv.Settings()
	if err != nil {
		t.root.Objects = []fyne.CanvasObject{notice(idioma.T("No se pueden leer los ajustes: ")+err.Error(), colRed)}
		return
	}
	if !t.dirty() {
		t.now = set
	}
	t.saved = set
	t.build()
}

func (t *settingsTab) build() {
	stopped := t.p.srv.Snapshot().State == core.Stopped
	f := form{set: &t.now, enabled: stopped, changed: t.changed, pure: t.p.srv.Snapshot().Pure()}
	list := vbox(12)
	if !stopped {
		list.Add(notice(idioma.T("Detén el servidor para cambiar los ajustes."), colSky))
	}
	if f.pure {
		list.Add(section(idioma.T("Servidor"), f.name(), f.port()))
		list.Add(section(idioma.T("Ahorro"), f.saver()))
		list.Add(section(idioma.T("Quién puede entrar"), setting(idioma.T("Cuentas"), idioma.T(core.BedrockAccounts), vbox(0)), f.whitelist()))
	} else {
		list.Add(f.look(t.p.u, t.preview, t.p.srv.Icon(), t.icon))
		list.Add(section(idioma.T("Servidor"), f.name(), f.ram(), f.port()))
		list.Add(section(idioma.T("Ahorro"), f.saver()))
		list.Add(section(idioma.T("Quién puede entrar"), f.nonPremium(), t.bedrock(f), f.whitelist()))
	}
	list.Add(section(idioma.T("Juego"), f.game()...))
	if !t.p.srv.HasWorld() {
		list.Add(section(idioma.T("Mundo"), f.world()...))
	}
	del := danger(idioma.T("Eliminar servidor"), theme.DeleteIcon(), t.p.delete)
	help := idioma.T("Borra también su mundo. Podrás guardar una copia")
	if !stopped {
		del.Disable()
		help = idioma.T("Detén el servidor primero")
	}
	list.Add(card(setting(idioma.T("Eliminar servidor"), help, del)))

	t.status = newLine("", 14, colText, false)
	t.save = primary(idioma.T("Guardar"), theme.DocumentSaveIcon(), t.trySave)
	discard := button(idioma.T("Descartar"), nil, func() { t.now = t.saved; t.build() })
	bg := box(colRaised, 12)
	t.bar = container.NewStack(bg, pad(container.NewBorder(nil, nil, nil, hbox(8, discard, t.save), centerV(t.status)), 10, 16))
	scroll := container.NewVScroll(list)
	if len(t.root.Objects) == 1 { // no saltar arriba al reconstruir
		if old, ok := t.root.Objects[0].(*fyne.Container); ok && len(old.Objects) > 0 {
			if s, ok := old.Objects[0].(*container.Scroll); ok {
				scroll.Offset = s.Offset
			}
		}
	}
	t.root.Objects = []fyne.CanvasObject{container.NewBorder(nil, pad(t.bar, 5, 0), nil, nil, scroll)}
	t.changed()
	t.root.Refresh()
}

func (t *settingsTab) bedrock(f form) fyne.CanvasObject {
	v, help := t.p.srv.Snapshot(), idioma.T(core.BedrockShort)
	if why := core.BedrockReason(v.Provider, v.Version); why != "" {
		f.enabled, help = false, capital(why)
	}
	return setting(idioma.T(core.BedrockTitle), help, f.toggle(&t.now.Bedrock))
}

// icon se guarda al momento; Minecraft lo lee al iniciar.
func (t *settingsTab) icon(b []byte) {
	if err := t.p.srv.SetIcon(b); err != nil {
		t.p.u.fail(err)
	} else if t.p.srv.Snapshot().State != core.Stopped {
		t.p.u.toast(idioma.T("Icono guardado: se verá la próxima vez que inicies el servidor"), false)
	}
	t.build()
}

func (t *settingsTab) changed() {
	t.preview.set(t.now, t.p.srv.Icon())
	visible(t.bar, t.dirty() && t.p.srv.Snapshot().State == core.Stopped)
	if err := t.now.Validate(); err != nil {
		t.status.set(capital(err.Error()), colRed)
		t.save.Disable()
		return
	}
	t.status.set(idioma.T("Tienes cambios sin guardar"), colText)
	t.save.Enable()
}

func (t *settingsTab) trySave() {
	if t.p.srv.HasWorld() && t.now.NonPremium != t.saved.NonPremium {
		t.p.u.ask(idioma.T("Cambiar cuentas"), idioma.T("Al cambiar entre premium y no premium, los jugadores pueden perder su inventario y su posición. Antes se guarda una copia del mundo."),
			idioma.T("Hacer la copia y guardar"), false, t.write)
		return
	}
	if t.now.Bedrock && !t.saved.Bedrock {
		t.p.u.ask(idioma.T(core.BedrockTitle), idioma.T(core.BedrockAsk), idioma.T("Activar y guardar"), false, t.write)
		return
	}
	t.write()
}

func (t *settingsTab) write() {
	set, u, p := t.now, t.p.u, t.p
	t.save.Disable()
	u.async(func() {
		path, err := p.srv.UpdateSettings(set)
		fyne.Do(func() {
			if err != nil {
				u.fail(err)
				t.changed()
				return
			}
			t.saved = set
			p.reload()
			u.refresh()
			if path != "" {
				u.toast(idioma.T("Ajustes guardados. Copia del mundo: ")+path, false)
				return
			}
			u.toast(idioma.T("Ajustes guardados"), false)
		})
	})
}
