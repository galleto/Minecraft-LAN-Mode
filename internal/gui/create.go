package gui

import (
	"context"
	"errors"
	"image/color"
	"net/url"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/sysinfo"
	"github.com/galleto/CraftEnCasa/internal/world"
)

// createPage reune todo lo necesario para un servidor nuevo.
type createPage struct {
	u       *ui
	root    *fyne.Container
	scroll  *container.Scroll
	prov    provider.Provider
	bedrock bool // quien lo crea juega en Bedrock
	set     core.Settings
	version string // vacia: la recomendada
	loadErr error
	world   *world.World // nil: mundo nuevo
	owner   string
	eula    bool
	more    bool
	busy    bool // comprobando o copiando un mundo

	problem  *line
	goBtn    *bigButton
	notes    *fyne.Container
	notesKey string
	verText  *line
	verSub   *line
}

func newCreatePage(u *ui) *createPage {
	c := &createPage{u: u, root: container.NewStack(), prov: provider.All()[0]}
	c.reset()
	c.askVersions()
	return c
}

func (c *createPage) reset() {
	if c.world != nil {
		c.world.Close()
	}
	c.bedrock, c.prov = false, provider.All()[0]
	c.world, c.owner, c.version, c.eula, c.more, c.busy, c.scroll = nil, "", "", false, false, false, nil
	c.set = core.DefaultSettings()
	_, c.set.RAMMB = sysinfo.ServerRAM(sysinfo.MemoryMB())
	c.set.Port = c.u.app.FreePort()
	c.build()
}

func (c *createPage) focus() {
	if !c.busy && c.loadErr != nil {
		c.askVersions()
	}
}

func (c *createPage) askVersions() {
	c.loadErr = nil
	prov := c.prov
	c.u.loadVersions(prov, func(all []provider.Version, err error) {
		if prov != c.prov {
			return
		}
		c.loadErr = err
		if _, ok := provider.Find(all, c.version); err == nil && !ok {
			c.version = ""
		}
		c.changed()
	})
}

func (c *createPage) versions() []provider.Version { return c.u.versions[c.prov.ID()] }

// setType cambia el tipo de servidor y conserva la version si tambien la tiene.
func (c *createPage) setType(p provider.Provider) {
	c.prov = p
	c.build()
	c.askVersions()
}

// setEdition elige Java o Bedrock; both deja entrar tambien a los de la otra.
func (c *createPage) setEdition(bedrock, both bool) {
	if bedrock && c.pureReason() != "" {
		both = true
	}
	before := c.pure()
	c.bedrock, c.set.Bedrock = bedrock, both
	next := c.prov
	switch {
	case both:
		next, _ = provider.Get("paper")
	case bedrock:
		next, _ = provider.Get(provider.BedrockID)
	case before:
		next = provider.All()[0]
	}
	c.prov = next
	if pure := c.pure(); pure != before {
		c.set.NonPremium, c.set.Port = !pure, c.u.app.FreePort()
		if pure {
			c.set.Port = c.u.app.FreeBedrockPort()
			if c.set.Gamemode == "spectator" {
				c.set.Gamemode = "survival"
			}
		}
	}
	c.version = ""
	c.setType(next)
}

// pure: el servidor oficial de Bedrock, sin nada de Java.
func (c *createPage) pure() bool { return c.prov.ID() == provider.BedrockID }

// pureReason explica por que no se puede; vacio si se puede.
func (c *createPage) pureReason() string {
	if c.world != nil {
		return "tu mundo es de Java, así que entran los dos"
	}
	if why := provider.BedrockSystem(); why != "" {
		return why + ": se usará uno de Java en el que entran los dos"
	}
	return ""
}

func (c *createPage) chosen() string {
	switch {
	case c.version != "" || c.versions() == nil:
		return c.version
	case c.world != nil:
		return provider.ForWorld(c.versions(), c.world.Version)
	}
	return provider.Latest(c.versions())
}

func show(s string) string { return logline.Clean(strings.ToValidUTF8(s, "?")) }

func (c *createPage) build() {
	title, sub := "Nuevo servidor", "Ya está todo elegido: cambia solo lo que quieras."
	if len(c.u.app.Servers()) == 0 {
		title, sub = "Crea tu primer servidor", "En un par de clics tus amigos podrán entrar desde la misma red."
	}
	f := form{set: &c.set, enabled: true, changed: c.changed, pure: c.pure()}

	fresh := choiceCard("Mundo nuevo", "Empezar de cero", theme.ContentAddIcon(), c.world == nil, func() {
		if c.world != nil {
			c.reset()
		}
	})
	importSub := "Una carpeta o un .zip, también desde una USB"
	if c.world != nil {
		importSub = show(c.world.Name)
	}
	bring := choiceCard("Importar mi mundo", importSub, theme.FolderOpenIcon(), c.world != nil, func() { c.u.pickWorld(c.load) })

	java := choiceCard("Java", core.JavaEdition, theme.ComputerIcon(), !c.bedrock, func() { c.setEdition(false, false) })
	bedrock := choiceCard("Bedrock", core.BedrockEdition, phoneIcon, c.bedrock, func() { c.setEdition(true, false) })
	var also fyne.CanvasObject
	if c.bedrock {
		t, help := newToggle(c.set.Bedrock, func(on bool) { c.setEdition(true, on) }), core.AddJavaHelp
		if why := c.pureReason(); why != "" {
			t.off, help = true, capital(why)
		}
		also = setting(core.AddJava, help, t)
	} else {
		also = setting(core.AddBedrock, core.BedrockShort+", en el mismo mundo", newToggle(c.set.Bedrock, func(on bool) { c.setEdition(false, on) }))
	}
	edition := card(vbox(12, newLine(core.EditionAsk, 16, colText, true), pad(container.New(columns{12}, java, bedrock), 1, 1), also))

	basic := []fyne.CanvasObject{f.name()}
	if c.pure() {
		basic = append(basic, setting("Servidor oficial de Bedrock", core.BedrockPure, vbox(0)), setting("Cuentas", core.BedrockAccounts, vbox(0)))
	} else if c.set.Bedrock {
		basic = append(basic, setting("Tipo de servidor: Paper", core.BedrockUses, vbox(0)))
	} else {
		types := make([]fyne.CanvasObject, 0, 3)
		for _, p := range provider.All() {
			types = append(types, choiceCard(p.Name(), p.About(), nil, p == c.prov, func() { c.setType(p) }))
		}
		basic = append(basic, vbox(8, newLine("Tipo de servidor", 14, colText, true), pad(container.New(columns{8}, types...), 1, 1)))
	}
	c.verText, c.verSub = tag("", 14, colText, true), newLine("", 12, colDim, false)
	pick := hbox(12, centerV(c.verText))
	if !c.pure() {
		pick.Add(button("Cambiar", nil, func() {
			c.u.pickVersion(c.prov, c.chosen(), func(id string) { c.version = id; c.changed() })
		}))
	}
	basic = append(basic, container.NewBorder(nil, nil, nil, pick, centerV(vbox(1, newLine("Versión de Minecraft", 14, colText, true), c.verSub))))
	if c.world != nil && c.world.HasOwner {
		basic = append(basic, setting("Tu nombre de jugador", "Para conservar tu inventario y tu posición. Igual que en el juego",
			f.entry(220, c.owner, "Vacío: no conservar", func(s string) { c.owner = strings.TrimSpace(s) })))
	}
	if !c.pure() {
		basic = append(basic, f.nonPremium())
	}

	page := vbox(12, pad(vbox(2, newLine(title, 27, colCream, true), newLine(sub, 14, colCreamD, false)), 4, 2),
		edition)
	if !c.pure() { // importar es para mundos de Java
		page.Add(pad(container.New(columns{12}, fresh, bring), 1, 1))
	}
	if c.world != nil {
		v := show(c.world.Version)
		if v == "" {
			v = "versión desconocida"
		}
		page.Add(notice("Mundo de la "+v+", "+core.Size(c.world.Size)+". Se copia: el original no se modifica.", colGreen))
	}
	page.Add(card(vbox(14, basic...)))
	c.notes, c.notesKey = vbox(8), ""
	page.Add(c.notes)

	icon := theme.MenuExpandIcon()
	if c.more {
		icon = theme.MenuDropDownIcon()
	}
	more := newPress(pad(container.NewBorder(nil, nil, widget.NewIcon(icon), nil,
		pad(newLine("Más ajustes: modo, dificultad, semilla, puerto…", 14, colText, true), 0, 8)), 12, 16), func() { c.more = !c.more; c.build() })
	more.fill, more.radius = colCard, 12
	page.Add(more)
	if c.more {
		page.Add(section("Juego", f.game()...))
		if c.world == nil {
			page.Add(section("Mundo", f.world()...))
		}
		page.Add(section("Equipo y acceso", f.access()...))
	}

	check := widget.NewCheck("He leído y acepto la EULA de Minecraft", func(on bool) { c.eula = on; c.changed() })
	check.Checked = c.eula
	link, _ := url.Parse(config.EULAURL)
	c.goBtn = newBigButton(210, c.confirm)
	c.goBtn.set("green", "Crear e iniciar", theme.MediaPlayIcon())
	c.problem = newLine("", 13, colDim, false)
	foot := container.NewStack(box(colCard, 12), pad(container.NewBorder(nil, nil, nil, centerV(c.goBtn.btn),
		vbox(0, container.NewHBox(check, widget.NewHyperlink("Leerla", link)), pad(c.problem, 0, 8))), 12, 16))

	scroll := container.NewVScroll(page)
	if c.scroll != nil {
		scroll.Offset = c.scroll.Offset
	}
	c.scroll = scroll
	c.root.Objects = []fyne.CanvasObject{pad(container.NewBorder(nil, pad(foot, 6, 0), nil, nil, scroll), 20, 24)}
	c.changed()
	c.root.Refresh()
}

func choiceCard(title, sub string, icon fyne.Resource, selected bool, tap func()) *press {
	name := theme.ColorNameForeground
	if selected {
		name = theme.ColorNamePrimary
	}
	var body fyne.CanvasObject
	if icon != nil {
		img := widget.NewIcon(theme.NewColoredResource(icon, name))
		body = pad(container.NewBorder(nil, nil, container.NewCenter(container.NewGridWrap(fyne.NewSize(30, 30), img)), nil,
			pad(centerV(vbox(2, newLine(title, 16, colText, true), newLine(sub, 12, colDim, false))), 0, 14)), 16, 18)
	} else { // tarjeta estrecha: el texto ocupa las lineas que necesite
		text := para(sub)
		text.SizeName = theme.SizeNameCaptionText
		body = pad(container.NewBorder(newLine(title, 16, colText, true), nil, nil, nil, pad(text, -4, -8)), 12, 14)
	}
	p := newPress(body, tap)
	p.fill, p.hover, p.radius = colCard, colRaised, 12
	p.stroke = colLine
	if selected {
		p.stroke = colGreen
	}
	return p
}

// changed actualiza lo que depende de otros campos sin reconstruir la pagina.
func (c *createPage) changed() {
	if c.goBtn == nil {
		return
	}
	v := c.chosen()
	text, sub := v, "Tus amigos tienen que usar la misma"
	switch {
	case v == "" && c.loadErr != nil:
		text, sub = "Sin conexión", capital(c.loadErr.Error())
	case v == "":
		text = "Buscando…"
	case c.world != nil && v == provider.Match(c.versions(), c.world.Version):
		sub = "La de tu mundo, recomendada"
	case c.world != nil && len(core.ImportRisks(c.versions(), v, c.prov.Name(), c.world)) == 0:
		sub = "La copia de tu mundo se actualizará a esta versión"
	case v == provider.Latest(c.versions()):
		sub = "La última, recomendada"
		if i := provider.Newest(c.versions()); i != v {
			sub = "Recomendada: la " + i + " aún está en pruebas en " + c.prov.Name()
		}
	case isSnapshot(c.versions(), v):
		sub = core.SnapshotWarning
	}
	if c.pure() && v != "" {
		sub = "La última: es la que usan los celulares al día"
	}
	c.verText.set(text, colText)
	c.verSub.set(sub, colDim)

	notes := core.ImportRisks(c.versions(), v, c.prov.Name(), c.world)
	if c.world == nil && !isSnapshot(c.versions(), v) {
		notes = append(notes, core.VersionRisks(c.versions(), c.prov.Name(), v)...)
	}
	if c.set.NonPremium {
		notes = append(notes, core.NonPremiumWarning)
	}
	if key := strings.Join(notes, "\n"); key != c.notesKey {
		c.notesKey = key
		c.notes.Objects = nil
		for _, n := range notes {
			c.notes.Add(notice(n, colGold))
		}
		c.scroll.Content.Refresh() // recoloca lo que hay debajo
	}

	problem, tone := "", colDim
	if err := c.set.Validate(); err != nil {
		problem, tone = capital(err.Error()), colRed
	} else if c.owner != "" && core.CheckPlayerName(c.owner) != nil {
		problem, tone = capital(core.CheckPlayerName(c.owner).Error()), colRed
	} else if v == "" {
		problem = "Hace falta internet para elegir la versión"
	} else if why := core.BedrockReason(c.prov.ID(), v); c.set.Bedrock && why != "" {
		problem, tone = "Bedrock "+why, colRed
	} else if !c.eula {
		problem = "Marca la casilla para poder crear el servidor"
	}
	c.problem.set(problem, tone)
	c.goBtn.btn.setEnabled(problem == "")
}

// load comprueba el mundo elegido y lo pone en la pagina.
func (c *createPage) load(path string) {
	if c.busy {
		return
	}
	c.busy = true
	m := c.u.modal("Comprobando el mundo", 380, slim(widget.NewProgressBarInfinite()))
	m.canClose = false
	c.u.async(func() {
		w, err := world.Open(path)
		fyne.Do(func() {
			c.busy = false
			m.close()
			if err != nil {
				c.u.fail(err)
				return
			}
			if c.world != nil {
				c.world.Close()
			}
			c.world, c.version, c.owner = w, "", ""
			c.set = c.set.ForWorld(w)
			c.build()
		})
	})
}

func (c *createPage) confirm() {
	risks := core.ImportRisks(c.versions(), c.chosen(), c.prov.Name(), c.world)
	if len(risks) == 0 {
		c.run()
		return
	}
	c.u.ask("Antes de seguir", strings.Join(risks, "\n\n")+"\n\nTu mundo original no se toca en ningún caso.", "Seguir de todos modos", true, c.run)
}

func (c *createPage) run() {
	o := core.CreateOptions{Settings: c.set, Provider: c.prov.ID(), Version: c.chosen(), AcceptEULA: c.eula}
	if c.world == nil {
		s, err := c.u.app.Create(o)
		if err != nil {
			c.u.fail(err)
			return
		}
		c.created(s)
		return
	}
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	bar, count := newBar(), newLine("", 12, colDim, false)
	m := c.u.modal("Copiando tu mundo", 460, vbox(10, flush(para("El original no se modifica.")), slim(bar), count), button("Cancelar", nil, cancel))
	m.canClose = false
	w, owner := c.world, c.owner
	c.u.async(func() {
		defer cancel()
		s, err := c.u.app.CreateFromWorld(ctx, o, w, owner, func(done, total int64) {
			fyne.Do(func() {
				bar.SetValue(float64(done) / float64(max(total, 1)))
				count.set(core.Size(done)+" de "+core.Size(total), colDim)
			})
		})
		fyne.Do(func() {
			c.busy = false
			m.close()
			switch {
			case errors.Is(err, context.Canceled):
				c.u.toast("Importación cancelada. No quedó nada a medias.", false)
			case err != nil:
				c.u.fail(err)
			default:
				c.created(s)
			}
		})
	})
}

func (c *createPage) created(s *core.Server) {
	c.reset()
	c.u.open(s)
	c.u.launch(s)
}

// pickWorld busca un mundo por carpetas o con la ruta.
func (u *ui) pickWorld(pick func(string)) {
	var m *modal
	choose := func(p string) { m.close(); pick(p) }
	rows := vbox(3)
	scroll := container.NewVScroll(rows)
	where := newLine("", 13, colDim, false)
	places := vbox(3)
	var tabs []*press
	home, dir := "", ""
	var up *widget.Button
	turn := 0

	var open func(string)
	open = func(path string) {
		stopSpin(rows)
		dir = path
		where.set(show(path), colDim)
		rows.Objects = []fyne.CanvasObject{widget.NewProgressBarInfinite()}
		rows.Refresh()
		if path == home || filepath.Dir(path) == path {
			up.Disable()
		} else {
			up.Enable()
		}
		turn++
		mine := turn
		u.async(func() { // una USB puede tardar
			list, err := world.List(path)
			fyne.Do(func() {
				if mine != turn {
					return
				}
				stopSpin(rows)
				rows.Objects = nil
				for _, p := range list {
					icon, tone, tap := theme.FolderIcon(), colDim, func() { open(p.Path) }
					if p.Kind != world.KindDir {
						icon, tone, tap = theme.NewColoredResource(theme.HomeIcon(), theme.ColorNamePrimary), colGreen, func() { choose(p.Path) }
					}
					rows.Add(newPress(pad(container.NewBorder(nil, nil, widget.NewIcon(icon), tag(p.Kind, 12, tone, false),
						pad(newLine(show(p.Label), 14, colText, p.Kind != world.KindDir), 0, 8)), 7, 10), tap))
				}
				switch {
				case err != nil:
					rows.Add(notice("No se puede abrir esa carpeta: "+err.Error(), colRed))
				case len(list) == 0:
					rows.Add(pad(hint("Aquí no hay carpetas ni archivos .zip."), 8, 8))
				}
				rows.Refresh()
				scroll.ScrollToTop()
			})
		})
	}
	up = button("Subir", theme.MoveUpIcon(), func() { open(filepath.Dir(dir)) })

	for i, p := range world.Places(world.Place{Path: u.app.BackupsDir(), Label: "Copias de esta app"}) {
		t := newPress(pad(newLine(show(p.Label), 14, colText, true), 9, 12), nil)
		t.tap = func() {
			for j, x := range tabs {
				x.fill = color.Transparent
				if j == i {
					x.fill = colRaised
				}
				x.Refresh()
			}
			home = p.Path
			open(p.Path)
		}
		tabs = append(tabs, t)
		places.Add(t)
	}
	path := widget.NewEntry()
	path.SetPlaceHolder("O pega aquí la ruta de la carpeta o del .zip")
	path.OnSubmitted = func(s string) {
		if strings.TrimSpace(s) != "" {
			choose(s)
		}
	}
	body := container.NewBorder(hint("Elige la carpeta de tu mundo o un .zip. También puedes arrastrarlo a la ventana."),
		container.NewBorder(nil, nil, nil, button("Abrir", nil, func() { path.OnSubmitted(path.Text) }), path),
		fixedWidth(212, pad(container.NewVScroll(places), 8, 0)), nil,
		pad(container.NewBorder(container.NewBorder(nil, nil, nil, up, centerV(where)), nil, nil, nil, pad(scroll, 6, 0)), 8, 10))
	m = u.modal("Importar mi mundo", 720, fixedHeight(430, body), button("Cancelar", nil, func() { m.close() }))
	if len(tabs) > 0 {
		tabs[0].tap()
	}
}
