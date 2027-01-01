package gui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/color"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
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
	placed  bool // ya se eligio servidor local
	bedrock bool // quien lo crea juega en Bedrock
	set     core.Settings
	version string // vacia: la recomendada
	loadErr error
	world   *world.World // nil: mundo nuevo
	owner   string
	eula    bool
	more    bool
	only    string         // unica version que admite mods y Bedrock a la vez
	busy    bool           // comprobando o copiando un mundo
	pack    *provider.Pack // modpack elegido: decide el tipo y la version
	packID  string
	picks   []core.Wanted // plugins o mods que se instalaran al iniciar
	icon    []byte
	preview *preview

	problem  *line
	goBtn    *bigButton
	later    *widget.Button
	wait     bool // solo crear, para revisarlo antes de iniciar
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
	c.pack, c.picks, c.icon, c.preview, c.only = nil, nil, nil, newPreview(), ""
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
	c.loadErr, c.only = nil, ""
	prov := c.prov
	if c.cross() {
		c.u.async(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			only, err := bedrockModVersion(ctx, prov.ID())
			fyne.Do(func() {
				if prov != c.prov || !c.cross() {
					return
				}
				c.only, c.loadErr = only, err
				c.changed()
			})
		})
	}
	c.u.loadVersions(prov, func(all []provider.Version, err error) {
		if prov != c.prov {
			return
		}
		c.loadErr = cmp.Or(err, c.loadErr)
		if _, ok := provider.Find(all, c.version); err == nil && !ok {
			c.version = ""
		}
		c.changed()
	})
}

// cross: un servidor con mods en el que tambien entran los de Bedrock.
func (c *createPage) cross() bool { return c.set.Bedrock && provider.BedrockMods(c.prov.ID()) }

func (c *createPage) versions() []provider.Version { return c.u.versions[c.prov.ID()] }

// setType cambia el tipo de servidor y conserva la version si tambien la tiene.
func (c *createPage) setType(p provider.Provider) {
	if p != c.prov {
		c.picks = nil // son para un tipo concreto
	}
	c.prov, c.pack = p, nil
	_, mods := provider.AddonKindIn(p.ID(), "mods")
	c.set.Fly = mods // muchos mods hacen volar, y el servidor expulsaria al jugador
	c.build()
	c.askVersions()
}

// setEdition elige Java o Bedrock; both deja entrar tambien a los de la otra.
func (c *createPage) setEdition(bedrock, both bool) {
	if bedrock && c.pureReason() != "" {
		both = true
	}
	before := c.pure()
	c.picks, c.pack = nil, nil
	c.bedrock, c.set.Bedrock = bedrock, both
	next := c.prov
	switch {
	case both && !provider.BedrockMods(next.ID()):
		next, _ = provider.Get("paper")
	case both: // sigue con mods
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
		return idioma.T("tu mundo es de Java, así que entran los dos")
	}
	if why := provider.BedrockSystem(); why != "" {
		return why + idioma.T(": se usará uno de Java en el que entran los dos")
	}
	return ""
}

func (c *createPage) chosen() string {
	switch {
	case c.cross():
		return c.only
	case c.version != "" || c.versions() == nil:
		return c.version
	case c.world != nil:
		return provider.ForWorld(c.versions(), c.world.Version)
	}
	return provider.Latest(c.versions())
}

func show(s string) string { return logline.Clean(strings.ToValidUTF8(s, "?")) }

func (c *createPage) build() {
	title, sub := idioma.T("Nuevo servidor"), idioma.T("Ya está todo elegido: cambia solo lo que quieras.")
	if len(c.u.app.Servers()) == 0 {
		title, sub = idioma.T("Crea tu primer servidor"), idioma.T("En un par de clics tus amigos podrán entrar desde la misma red.")
	}
	far := c.set.Remote
	if far {
		sub = idioma.T("Tus amigos entran desde su casa, y solo los que tú aceptes.")
	}
	f := form{set: &c.set, enabled: true, changed: c.changed, pure: c.pure()}

	fresh := choiceCard(idioma.T("Mundo nuevo"), idioma.T("Empezar de cero"), theme.ContentAddIcon(), c.world == nil, func() {
		if c.world != nil {
			c.reset()
			if far {
				c.placeFar()
			}
		}
	})
	importSub := idioma.T("Una carpeta o un .zip, también desde una USB")
	if c.world != nil {
		importSub = show(c.world.Name)
	}
	bring := choiceCard(idioma.T("Importar mi mundo"), importSub, theme.FolderOpenIcon(), c.world != nil, func() { c.u.pickWorld(c.load) })

	java := choiceCard("Java", idioma.T(core.JavaEdition), theme.ComputerIcon(), !c.bedrock, func() {
		c.setEdition(false, false)
	})
	bedrock := choiceCard("Bedrock", idioma.T(core.BedrockEdition), phoneIcon, c.bedrock, func() {
		c.setEdition(true, false)
	})
	var also fyne.CanvasObject
	if c.bedrock {
		t, help := newToggle(c.set.Bedrock, func(on bool) { c.setEdition(true, on) }), idioma.T(core.AddJavaHelp)
		if why := c.pureReason(); why != "" {
			t.off, help = true, capital(why)
		}
		also = setting(idioma.T(core.AddJava), help, t)
	} else {
		also = setting(idioma.T(core.AddBedrock), idioma.T(core.BedrockShort)+idioma.T(", en el mismo mundo"), newToggle(c.set.Bedrock, func(on bool) { c.setEdition(false, on) }))
	}
	who := vbox(12, newLine(idioma.T(core.EditionAsk), 16, colText, true), pad(container.New(columns{12}, java, bedrock), 1, 1), also)
	switch {
	case c.pure():
		who.Add(notice(idioma.T(core.BedrockBeta), colGold))
	case c.cross():
		who.Add(notice(idioma.T(core.BothMods), colGold))
	case c.set.Bedrock:
		who.Add(notice(idioma.T(core.BothOK)+" "+idioma.T(core.BothMods), colSky))
	}
	if far {
		who.Add(notice(idioma.T(core.RemoteLimits), colGold))
	}
	edition := card(who)

	basic := []fyne.CanvasObject{f.name()}
	var how fyne.CanvasObject // como quiere jugar
	if c.pure() {
		basic = append(basic, setting(idioma.T("Servidor oficial de Bedrock"), idioma.T(core.BedrockPure), vbox(0)), setting(idioma.T("Cuentas"), idioma.T(core.BedrockAccounts), vbox(0)))
	} else {
		how = c.howCard()
	}
	c.verText, c.verSub = tag("", 14, colText, true), newLine("", 12, colDim, false)
	pick := hbox(12, centerV(c.verText))
	if !c.pure() && c.pack == nil && !c.cross() {
		pick.Add(button(idioma.T("Cambiar"), nil, func() {
			c.u.pickVersion(c.prov, c.chosen(), func(id string) {
				if len(c.picks) > 0 && id != c.chosen() {
					c.picks = nil
					c.u.toast(idioma.T("Elige otra vez los complementos: dependen de la versión"), false)
				}
				c.version = id
				c.build()
			})
		}))
	}
	basic = append(basic, container.NewBorder(nil, nil, nil, pick, centerV(vbox(1, newLine(idioma.T("Versión de Minecraft"), 14, colText, true), c.verSub))))
	if c.world != nil && c.world.HasOwner {
		basic = append(basic, setting(idioma.T("Tu nombre de jugador"), idioma.T("Para conservar tu inventario y tu posición. Igual que en el juego"),
			f.entry(220, c.owner, idioma.T("Vacío: no conservar"), func(s string) { c.owner = strings.TrimSpace(s) })))
	}
	if !c.pure() {
		basic = append(basic, f.nonPremium())
	}

	place := idioma.T(core.PlaceLocal)
	if far {
		place = idioma.T(core.PlaceRemote)
	}
	where := container.NewHBox(centerV(tag(place, 13, colCreamD, true)), button(idioma.T("Cambiar"), nil, func() { c.place(false) }))
	page := vbox(12, pad(container.NewBorder(nil, nil, nil, pad(centerV(where), 0, 8),
		vbox(2, newLine(title, 27, colCream, true), newLine(sub, 14, colCreamD, false))), 4, 2),
		edition)
	if !c.pure() { // importar es para mundos de Java
		page.Add(pad(container.New(columns{12}, fresh, bring), 1, 1))
	}
	if c.world != nil {
		v := show(c.world.Version)
		if v == "" {
			v = idioma.T("versión desconocida")
		}
		page.Add(notice(idioma.T("Mundo de la ")+v+", "+core.Size(c.world.Size)+idioma.T(". Se copia: el original no se modifica."), colGreen))
	}
	if how != nil {
		page.Add(how)
	}
	page.Add(card(vbox(14, basic...)))
	if extras := c.extrasCard(); extras != nil {
		page.Add(extras)
	}
	if !c.pure() {
		page.Add(f.look(c.u, c.preview, c.icon, func(b []byte) { c.icon = b; c.build() }))
	}
	c.notes, c.notesKey = vbox(8), ""
	page.Add(c.notes)

	icon := theme.MenuExpandIcon()
	if c.more {
		icon = theme.MenuDropDownIcon()
	}
	more := newPress(pad(container.NewBorder(nil, nil, widget.NewIcon(icon), nil,
		pad(newLine(idioma.T("Más ajustes: modo, dificultad, semilla, puerto…"), 14, colText, true), 0, 8)), 12, 16), func() { c.more = !c.more; c.build() })
	more.fill, more.radius = colCard, 12
	page.Add(more)
	if c.more {
		page.Add(section(idioma.T("Juego"), f.game()...))
		if c.world == nil {
			page.Add(section(idioma.T("Mundo"), f.world()...))
		}
		page.Add(section(idioma.T("Equipo y acceso"), f.access()...))
		page.Add(section(idioma.T("Ahorro"), f.saver()))
	}

	check := widget.NewCheck(idioma.T("He leído y acepto la EULA de Minecraft"), func(on bool) { c.eula = on; c.changed() })
	check.Checked = c.eula
	link, _ := url.Parse(config.EULAURL)
	c.goBtn = newBigButton(210, func() { c.wait = false; c.confirm() })
	c.later = button(idioma.T("Crear sin iniciar"), nil, func() { c.wait = true; c.confirm() })
	c.goBtn.set("green", idioma.T("Crear e iniciar"), theme.MediaPlayIcon())
	c.problem = newLine("", 13, colDim, false)
	foot := container.NewStack(box(colCard, 12), pad(container.NewBorder(nil, nil, nil, centerV(c.goBtn.btn),
		vbox(0, container.NewHBox(check, widget.NewHyperlink(idioma.T("Leerla"), link)), container.NewBorder(nil, nil, c.later, nil, pad(c.problem, 0, 8)))), 12, 16))

	scroll := container.NewVScroll(page)
	if c.scroll != nil {
		scroll.Offset = c.scroll.Offset
	}
	c.scroll = scroll
	c.root.Objects = []fyne.CanvasObject{pad(container.NewBorder(nil, pad(foot, 6, 0), nil, nil, scroll), 20, 24)}
	if !c.placed {
		c.root.Objects = []fyne.CanvasObject{pad(c.placePage(), 20, 24)}
	}
	c.changed()
	c.root.Refresh()
}

// howCard pregunta que se quiere hacer, y solo despues que programa usar.
func (c *createPage) howCard() fyne.CanvasObject {
	if c.set.Bedrock {
		return c.howBedrock()
	}
	now := provider.StyleOf(c.prov.ID())
	var cards []fyne.CanvasObject
	for i, s := range provider.Styles() {
		about := s.About
		if i == 0 {
			about = idioma.T("Recomendado. ") + about
		}
		cards = append(cards, cookieCard(s.ID, s.Name, about, c.pack == nil && s.ID == now.ID, func() {
			if p, err := provider.Get(s.Types[0]); err == nil && (c.pack != nil || s.ID != now.ID) {
				c.setType(p)
			}
		}))
	}
	cards = append(cards, cookieCard("pack", "Modpack", idioma.T("Muchos mods ya listos para ir juntos"), c.pack != nil, c.pickPack))
	list := vbox(12, newLine(idioma.T("¿Cómo quieres jugar?"), 16, colText, true), pad(container.New(columns{8}, cards...), 1, 1))
	switch {
	case c.pack != nil:
		list.Add(setting(show(c.pack.Title)+" "+show(c.pack.Version), idioma.T("Para ")+c.prov.Name()+" "+c.pack.Game, button(idioma.T("Cambiar"), nil, c.pickPack)))
		list.Add(notice(idioma.T("Cada amigo tiene que instalar este mismo modpack en su launcher. El mundo queda ligado a él: sin sus mods, lo que agregan desaparece."), colSky))
		return card(list)
	case len(now.Types) > 1:
		var types []fyne.CanvasObject
		for i, id := range now.Types {
			p, err := provider.Get(id)
			if err != nil {
				continue
			}
			title := p.Name()
			if i == 0 {
				title += idioma.T(" · recomendado")
			}
			types = append(types, choiceCard(title, p.About(), nil, p == c.prov, func() { c.setType(p) }))
		}
		if now.ID == "mods" && c.world == nil {
			list.Add(pad(c.anyCard(), 1, 1))
		}
		list.Add(newLine(idioma.T("Programa del servidor"), 14, colText, true))
		for len(types) > 0 { // de dos en dos: los textos son largos
			n := min(2, len(types))
			list.Add(pad(container.New(columns{10}, types[:n]...), 1, 1))
			types = types[n:]
		}
	}
	if now.ID == "mods" {
		list.Add(pad(c.curseCard(), 1, 1))
	}
	list.Add(notice(now.World, colSky))
	return card(list)
}

// howBedrock: con los de Bedrock dentro hay menos tipos posibles.
func (c *createPage) howBedrock() fyne.CanvasObject {
	to := func(id string) func() {
		return func() {
			if p, err := provider.Get(id); err == nil && p != c.prov {
				c.setType(p)
			}
		}
	}
	card2 := func(title, about, id string, on bool) fyne.CanvasObject {
		return choiceCard(title, about, nil, on, to(id))
	}
	id := c.prov.ID()
	mods := provider.BedrockMods(id)
	next := id
	if !mods {
		next = "fabric"
	}
	list := vbox(12, newLine(idioma.T("¿Cómo quieres jugar?"), 16, colText, true), pad(container.New(columns{10},
		cookieCard("plugins", idioma.T("Normal o con plugins"), idioma.T("Recomendado. Todos juegan a lo mismo, con Paper"), !mods, to("paper")),
		cookieCard("mods", idioma.T("Con mods"), idioma.T("Solo mods del servidor, con Fabric o NeoForge"), mods, to(next))), 1, 1))
	if mods {
		list.Add(newLine(idioma.T("Programa del servidor"), 14, colText, true))
		list.Add(pad(container.New(columns{10}, card2("Fabric · recomendado", idioma.T("El más ligero y con más mods de este tipo"), "fabric", id == "fabric"),
			card2("NeoForge", idioma.T("Para mods que solo están en NeoForge"), "neoforge", id == "neoforge")), 1, 1))
		list.Add(notice(idioma.T(core.BedrockModsHelp), colGold))
	} else {
		list.Add(notice(provider.StyleOf("paper").World, colSky))
	}
	return card(list)
}

// extrasCard es la lista de lo que se instalara al iniciar.
func (c *createPage) extrasCard() fyne.CanvasObject {
	kinds := provider.AddonsFor(c.prov.ID())
	if len(kinds) == 0 || c.pack != nil {
		return nil
	}
	list := vbox(8)
	buttons := hbox(8)
	for _, k := range kinds {
		buttons.Add(button(idioma.T("Elegir ")+k.Many, theme.ContentAddIcon(), func() { c.shop(k) }))
	}
	title := addonsTitle(c.prov.ID())
	list.Add(container.NewBorder(nil, nil, nil, buttons, centerV(vbox(1, newLine(title+idioma.T(" (opcional)"), 16, colText, true),
		newLine(idioma.T("Se bajan al iniciar, con lo que necesiten"), 12, colDim, false)))))
	for _, w := range c.picks {
		list.Add(container.NewStack(box(colRaised, 10), pad(container.NewBorder(nil, nil, nil, widget.NewButtonWithIcon("", theme.CancelIcon(), func() { c.toggle(w); c.build() }),
			centerV(newLine(w.Title, 14, colText, true))), 4, 12)))
	}
	list.Add(hint(idioma.T("¿Tienes tu propio archivo .jar? Pulsa \"Crear sin iniciar\" y súbelo en la pestaña ") + title + "."))
	return card(list)
}

func (c *createPage) picked(id string) bool {
	return slices.ContainsFunc(c.picks, func(w core.Wanted) bool { return w.ID == id })
}

func (c *createPage) toggle(w core.Wanted) {
	if c.picked(w.ID) {
		c.picks = slices.DeleteFunc(c.picks, func(x core.Wanted) bool { return x.ID == w.ID })
		return
	}
	c.picks = append(c.picks, w)
}

// shop abre el catalogo para marcar lo que se quiera.
func (c *createPage) shop(kind provider.AddonKind) {
	version, prov, only := c.chosen(), c.prov, c.cross()
	if version == "" {
		c.u.toast(idioma.T("Espera a que aparezca la versión de Minecraft"), true)
		return
	}
	shop := newCatalog(c.u, kind.Name, example(kind.Name))
	shop.find = func(ctx context.Context, q provider.Query) ([]provider.Addon, error) {
		q.Dir, q.ServerOnly = kind.Dir, only
		return searchAddons(ctx, prov.ID(), version, q)
	}
	shop.action = func(a provider.Addon) *widget.Button {
		w := core.Wanted{ID: a.ID, Title: show(a.Title), Dir: kind.Dir}
		tap := func() { c.toggle(w); shop.show() }
		if c.picked(a.ID) {
			return primary(idioma.T("Elegido"), theme.ConfirmIcon(), tap)
		}
		return button(idioma.T("Agregar"), theme.ContentAddIcon(), tap)
	}
	m := c.u.openCatalog(shop, idioma.T("Elegir ")+kind.Many, idioma.T("Marca los que quieras para ")+prov.Name()+" "+version+". "+idioma.T(core.AddonWarning), idioma.T("Listo"))
	m.onClose = func() { shop.stop(); c.build() }
}

// usePack deja elegido un modpack: el decide el tipo de servidor y la version.
func (c *createPage) usePack(pack provider.Pack, id string) {
	prov, err := provider.Get(pack.ServerType)
	if err != nil {
		c.u.fail(err)
		return
	}
	c.setType(prov)
	c.pack, c.packID, c.version = &pack, id, pack.Game
	if most, _ := sysinfo.ServerRAM(sysinfo.MemoryMB()); c.set.RAMMB < 4096 && most >= 5120 {
		c.set.RAMMB = 4096 // casi ningun modpack abre con menos
	}
	c.build()
}

// loadPack usa el modpack de un archivo.
func (c *createPage) loadPack(path string) {
	wait := c.u.modal(idioma.T("Revisando el modpack"), 420, slim(widget.NewProgressBarInfinite()))
	wait.canClose = false
	c.u.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		pack, err := openPack(ctx, path)
		fyne.Do(func() {
			wait.close()
			switch {
			case err != nil:
				c.u.fail(err)
			case len(pack.Missing) > 0:
				c.packMissing(pack)
			default:
				c.placed = true
				c.usePack(pack, "")
			}
		})
	})
}

func (c *createPage) pickPackFile() {
	c.u.pickPath(idioma.T("Usar un archivo"), idioma.T("Elige el Server Pack .zip o un .mrpack, sin descomprimir. También puedes arrastrarlo a la ventana."), world.KindPack, c.loadPack)
}

func (c *createPage) openCurse(text string) {
	q := url.Values{"class": {"modpacks"}}
	if text = strings.TrimSpace(text); text != "" {
		q.Set("search", text)
	}
	to := &url.URL{Scheme: "https", Host: "www.curseforge.com", Path: "/minecraft/search", RawQuery: q.Encode()}
	if err := c.u.fy.OpenURL(to); err != nil {
		c.u.fail(err)
	}
}

// betaTitle es un titulo con [Beta] en azul: funciona, pero aun se esta probando.
func betaTitle(text string, size float32) fyne.CanvasObject {
	return hbox(8, tag(text, size, colText, true), tag("[Beta]", size, colSky, true))
}

// curseCard deja a la vista que tambien se pueden usar los modpacks de CurseForge.
func (c *createPage) curseCard() fyne.CanvasObject {
	text := para(idioma.T("¿Tu modpack está ahí, como DeceasedCraft? Pulsa aquí y te digo cómo traerlo"))
	text.SizeName = theme.SizeNameCaptionText
	p := newPress(pad(container.NewBorder(betaTitle("CurseForge", 16), nil, nil, nil, pad(text, -4, -8)), 12, 14), c.showCurse)
	p.fill, p.hover, p.radius, p.stroke = colCard, colRaised, 12, alpha(colSky, 150)
	return p
}

// showCurse explica como traer un modpack de CurseForge, y que puede fallar.
func (c *createPage) showCurse() {
	var m *modal
	parts := []fyne.CanvasObject{betaTitle(idioma.T("Modpacks de CurseForge"), 16),
		notice(idioma.T("Está en pruebas: algunos modpacks pueden no abrir. Si te falla uno, mándame un reporte con la galleta mordida de la barra lateral."), colSky)}
	if curseOn() {
		parts = append(parts, container.NewHBox(primary(idioma.T("Buscar un modpack"), theme.SearchIcon(), func() { m.close(); c.findPack("") })))
	}
	parts = append(parts, c.curseHelp(&m, func() { c.openCurse("") }))
	m = c.u.modal(idioma.T("Traer un modpack"), 600, vbox(12, parts...), button(idioma.T("Cancelar"), nil, func() { m.close() }))
}

// anyCard es para quien solo se sabe el nombre de lo que quiere.
func (c *createPage) anyCard() fyne.CanvasObject {
	return card(vbox(10, newLine(idioma.T("¿Ya sabes qué mod o modpack quieres?"), 16, colText, true),
		flush(para(idioma.T("Búscalo por su nombre. No hace falta saber si es de Forge o de Fabric: la app lo elige por ti."))),
		container.NewHBox(primary(idioma.T("Buscar por nombre"), theme.SearchIcon(), c.anyMod))))
}

// curseHelp dice como traer un modpack que no esta en el catalogo. CurseForge no deja que
// una app como esta los baje sola.
func (c *createPage) curseHelp(m **modal, open func()) fyne.CanvasObject {
	return card(vbox(10, newLine(idioma.T("Tráelo de CurseForge"), 15, colText, true),
		flush(para(idioma.T("Se baja un solo archivo y la app instala lo demás:\n1. En CurseForge entra al modpack y abre Files.\n2. Elige la versión y, en Additional Files, baja el Server Pack.\n3. Vuelve aquí y pulsa Usar un archivo."))),
		container.NewHBox(button(idioma.T("Abrir CurseForge"), theme.SearchIcon(), open),
			primary(idioma.T("Usar un archivo"), theme.FolderOpenIcon(), func() { (*m).close(); c.pickPackFile() }))))
}

// packMissing explica que al modpack le faltan mods, antes de crear nada.
func (c *createPage) packMissing(p provider.Pack) {
	names := p.Missing[:min(len(p.Missing), 4)]
	var m *modal
	buttons := []fyne.CanvasObject{button(idioma.T("Cancelar"), nil, func() { m.close() })}
	if curseOn() { // alli esta completo
		name, _, _ := strings.Cut(p.Title, "[")
		buttons = append(buttons, primary(idioma.T("Buscar el completo"), theme.SearchIcon(), func() { m.close(); c.findPack(strings.TrimSpace(name)) }))
	}
	m = c.u.modal(idioma.T("Este modpack está incompleto"), 600, vbox(12,
		flush(para(fmt.Sprintf(idioma.T("A %s le faltan %d mods que su autor solo dejó en CurseForge: %s…\nSin ellos no funciona bien, y tus amigos podrían no poder entrar."), show(p.Title), len(p.Missing), show(strings.Join(names, ", "))))),
		c.curseHelp(&m, func() { c.openCurse(p.Title) })),
		buttons...)
}

// packBlocked: el autor quiere que se baje desde su pagina, y hay que respetarlo.
func (c *createPage) packBlocked(e *provider.BlockedError) {
	var m *modal
	m = c.u.modal(idioma.T("Este modpack se baja de su página"), 600, vbox(12, flush(para(capital(show(e.Error()))+".")),
		c.curseHelp(&m, func() {
			if to, err := url.Parse(e.Page + "/files"); err == nil {
				c.u.fy.OpenURL(to)
			}
		})), button(idioma.T("Cancelar"), nil, func() { m.close() }))
}

func (c *createPage) pickPack() { c.findPack("") }

// findPack abre el buscador, ya con un texto escrito si se sabe cual.
func (c *createPage) findPack(text string) {
	shop := newCatalog(c.u, "modpack", example("modpack"))
	shop.find = searchPacks
	shop.entry.SetText(text)
	var m *modal
	shop.empty = func(string) fyne.CanvasObject {
		return vbox(10, card(hint(idioma.T("¿No está el que buscabas? Revisa cómo se escribe o usa su archivo."))), c.curseHelp(&m, func() { c.openCurse(shop.entry.Text) }))
	}
	own := button(idioma.T("Traer de CurseForge [Beta]"), theme.FolderOpenIcon(), func() { m.close(); c.showCurse() })
	shop.action = func(a provider.Addon) *widget.Button {
		return button(idioma.T("Usar este"), theme.ContentAddIcon(), func() { m.close(); c.choosePack(a) })
	}
	m = c.u.openCatalog(shop, idioma.T("Elegir un modpack"), idioma.T("Son mods ya elegidos para funcionar juntos. Cada amigo tiene que instalar el mismo en su launcher. ")+idioma.T(core.AddonWarning), idioma.T("Cancelar"), own)
}

// choosePack revisa un modpack del catalogo y lo deja elegido.
func (c *createPage) choosePack(a provider.Addon) {
	wait := c.u.modal(idioma.T("Revisando ")+show(a.Title), 420, slim(widget.NewProgressBarInfinite()))
	wait.canClose = false
	c.u.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		find, id := resolvePack, a.ID
		if a.Curse {
			find, id = resolveCurse, ""
		}
		pack, err := find(ctx, a.ID)
		var blocked *provider.BlockedError
		fyne.Do(func() {
			wait.close()
			switch {
			case errors.As(err, &blocked):
				c.packBlocked(blocked)
			case err != nil:
				c.u.fail(err)
			case len(pack.Missing) > 0:
				c.packMissing(pack)
			default:
				c.usePack(pack, id)
			}
		})
	})
}

// anyMod busca por nombre sin preguntar nada mas: la app elige el tipo de servidor y la
// version que sirvan para todo lo marcado.
func (c *createPage) anyMod() {
	shop := newCatalog(c.u, "mod", "Create, DeceasedCraft")
	shop.find = findAny
	var m *modal
	shop.empty = func(string) fyne.CanvasObject {
		return vbox(10, card(hint(idioma.T("¿No es lo que buscabas? Revisa cómo se escribe. Si es un modpack, puede que solo esté en CurseForge:"))), c.curseHelp(&m, func() { c.openCurse(shop.entry.Text) }))
	}
	shop.action = func(a provider.Addon) *widget.Button {
		if a.Pack {
			return button(idioma.T("Usar este"), theme.ContentAddIcon(), func() { m.close(); c.choosePack(a) })
		}
		w := core.Wanted{ID: a.ID, Title: show(a.Title), Dir: "mods"}
		if c.picked(a.ID) {
			return primary(idioma.T("Elegido"), theme.ConfirmIcon(), func() { c.toggle(w); shop.show() })
		}
		return button(idioma.T("Agregar"), theme.ContentAddIcon(), func() { c.addAny(w, shop.show) })
	}
	m = c.u.openCatalog(shop, idioma.T("Buscar por nombre"), idioma.T("Escribe el nombre y elige: la app pone el tipo de servidor y la versión de Minecraft que necesita. ")+idioma.T(core.AddonWarning), idioma.T("Listo"),
		button(idioma.T("Traer de CurseForge [Beta]"), theme.FolderOpenIcon(), func() { m.close(); c.showCurse() }))
	m.onClose = func() { shop.stop(); c.build() }
}

// addAny agrega un mod y cambia el servidor a uno en el que funcionen todos.
func (c *createPage) addAny(w core.Wanted, then func()) {
	picks := append(slices.DeleteFunc(slices.Clone(c.picks), func(x core.Wanted) bool { return x.Dir != "mods" }), w)
	var ids []string
	for _, x := range picks {
		ids = append(ids, x.ID)
	}
	wait := c.u.modal(idioma.T("Viendo qué necesita ")+w.Title, 420, slim(widget.NewProgressBarInfinite()))
	wait.canClose = false
	c.u.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		fit, err := fitMods(ctx, ids)
		fyne.Do(func() {
			wait.close()
			prov, err2 := provider.Get(fit.ServerType)
			if err = cmp.Or(err, err2); err != nil {
				c.u.fail(err)
				return
			}
			c.setType(prov)
			c.picks, c.version = picks, fit.Game
			c.build()
			c.u.toast(fmt.Sprintf(idioma.T("Listo: %s va con %s %s. Ya quedó elegido."), w.Title, prov.Name(), fit.Game), false)
			then()
		})
	})
}

// cookieCard es una forma de jugar, con su galleta encima. Todas miden lo mismo.
func cookieCard(id, title, about string, selected bool, tap func()) *press {
	middle := func(text string, size fyne.ThemeSizeName, bold bool) *widget.Label {
		l := para(text)
		l.Alignment, l.SizeName, l.TextStyle.Bold = fyne.TextAlignCenter, size, bold
		return l
	}
	room := func(h float32, o fyne.CanvasObject) fyne.CanvasObject {
		r := canvas.NewRectangle(color.Transparent)
		r.SetMinSize(fyne.NewSize(0, h))
		return container.NewStack(r, container.NewVBox(o))
	}
	p := newPress(pad(vbox(0, container.NewCenter(pixels(drawStyle(id), 56)), room(52, middle(title, theme.SizeNameText, true)),
		pad(room(72, middle(about, theme.SizeNameCaptionText, false)), -6, 0)), 12, 2), tap)
	p.fill, p.hover, p.radius, p.stroke = colCard, colRaised, 12, colLine
	if selected {
		p.fill, p.stroke = mix(colCard, colGreen, .10), colGreen
	}
	return p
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
	text, sub := v, idioma.T("Tus amigos tienen que usar la misma")
	switch {
	case v == "" && c.loadErr != nil:
		text, sub = idioma.T("Sin conexión"), capital(c.loadErr.Error())
	case v == "":
		text = idioma.T("Buscando…")
	case c.world != nil && v == provider.Match(c.versions(), c.world.Version):
		sub = idioma.T("La de tu mundo, recomendada")
	case c.world != nil && len(core.ImportRisks(c.versions(), v, c.prov.Name(), c.world)) == 0:
		sub = idioma.T("La copia de tu mundo se actualizará a esta versión")
	case v == provider.Latest(c.versions()):
		sub = idioma.T("La última, recomendada")
		if i := provider.Newest(c.versions()); i != v {
			sub = idioma.T("Recomendada: la ") + i + idioma.T(" aún está en pruebas en ") + c.prov.Name()
		}
	case isSnapshot(c.versions(), v):
		sub = idioma.T(core.SnapshotWarning)
	}
	if c.cross() && v != "" {
		sub = idioma.T("La única con la que pueden entrar los de Bedrock si hay mods")
	}
	if c.pure() && v != "" {
		sub = idioma.T("La última: es la que usan los celulares al día")
	}
	c.verText.set(text, colText)
	c.verSub.set(sub, colDim)

	notes := core.ImportRisks(c.versions(), v, c.prov.Name(), c.world)
	if c.world == nil && !isSnapshot(c.versions(), v) {
		notes = append(notes, core.VersionRisks(c.versions(), c.prov.Name(), v)...)
	}
	if c.pack != nil && c.set.RAMMB < 4096 {
		notes = append(notes, idioma.T("Los modpacks suelen necesitar 4 GB de memoria o más, y este servidor tiene ")+gigas(c.set.RAMMB)+idioma.T(". Cámbialo en \"Más ajustes\" si tu equipo puede."))
	}
	if c.set.NonPremium {
		notes = append(notes, idioma.T(core.NonPremiumWarning))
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
		problem = idioma.T("Hace falta internet para elegir la versión")
	} else if why := core.BedrockReason(c.prov.ID(), v); c.set.Bedrock && why != "" {
		problem, tone = "Bedrock "+why, colRed
	} else if !c.eula {
		problem = idioma.T("Marca la casilla para poder crear el servidor")
	}
	c.problem.set(problem, tone)
	c.goBtn.btn.setEnabled(problem == "")
	if problem == "" {
		c.later.Enable()
	} else {
		c.later.Disable()
	}
	c.preview.set(c.set, c.icon)
}

// load comprueba el mundo elegido y lo pone en la pagina.
func (c *createPage) load(path string) {
	if c.busy {
		return
	}
	c.busy = true
	m := c.u.modal(idioma.T("Comprobando el mundo"), 380, slim(widget.NewProgressBarInfinite()))
	m.canClose = false
	c.u.async(func() {
		w, err := world.Open(path)
		isPack := err != nil && provider.LooksLikePack(path)
		fyne.Do(func() {
			c.busy = false
			m.close()
			if isPack { // lo arrastraron o lo eligieron como mundo
				c.loadPack(path)
				return
			}
			if err != nil {
				c.u.fail(err)
				return
			}
			c.placed = true // un mundo se importa a un servidor local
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
	c.u.ask(idioma.T("Antes de seguir"), strings.Join(risks, "\n\n")+idioma.T("\n\nTu mundo original no se toca en ningún caso."), idioma.T("Seguir de todos modos"), true, c.run)
}

func (c *createPage) run() {
	o := core.CreateOptions{Settings: c.set, Provider: c.prov.ID(), Version: c.chosen(), AcceptEULA: c.eula, Addons: c.picks, Icon: c.icon}
	if c.pack != nil {
		o.Pack = &core.Wanted{ID: c.packID, Title: show(c.pack.Title), File: c.pack.Path, Curse: c.pack.Curse, Page: c.pack.Page, Loader: c.pack.Loader}
		if c.packID == "" && c.pack.Version != "" {
			o.Pack.Title += " " + show(c.pack.Version) // sin catalogo, la version se dice aqui
		}
	}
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
	m := c.u.modal(idioma.T("Copiando tu mundo"), 460, vbox(10, flush(para(idioma.T("El original no se modifica."))), slim(bar), count), button(idioma.T("Cancelar"), nil, cancel))
	m.canClose = false
	w, owner := c.world, c.owner
	c.u.async(func() {
		defer cancel()
		s, err := c.u.app.CreateFromWorld(ctx, o, w, owner, func(done, total int64) {
			fyne.Do(func() {
				bar.SetValue(float64(done) / float64(max(total, 1)))
				count.set(core.Size(done)+idioma.T(" de ")+core.Size(total), colDim)
			})
		})
		fyne.Do(func() {
			c.busy = false
			m.close()
			switch {
			case errors.Is(err, context.Canceled):
				c.u.toast(idioma.T("Importación cancelada. No quedó nada a medias."), false)
			case err != nil:
				c.u.fail(err)
			default:
				c.created(s)
			}
		})
	})
}

func (c *createPage) created(s *core.Server) {
	wait := c.wait
	c.placed = false
	c.reset()
	c.u.open(s)
	if wait {
		c.u.toast(idioma.T("Servidor creado. Revísalo con calma y pulsa Iniciar cuando quieras."), false)
		return
	}
	c.u.launch(s)
}

// pickWorld busca un mundo por carpetas o con la ruta.
func (u *ui) pickWorld(pick func(string)) {
	u.pickPath(idioma.T("Importar mi mundo"), idioma.T("Elige la carpeta de tu mundo o un .zip. También puedes arrastrarlo a la ventana."), world.KindZip, pick)
}

// pickPath busca un mundo (KindZip) o un archivo de otra clase.
func (u *ui) pickPath(title, help, kind string, pick func(string)) {
	list, files := world.List, kind != world.KindZip
	if files {
		list = func(dir string) ([]world.Place, error) { return world.ListFiles(dir, kind) }
	}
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
			found, err := list(path)
			fyne.Do(func() {
				if mine != turn {
					return
				}
				stopSpin(rows)
				rows.Objects = nil
				for _, p := range found {
					icon, tone, tap := theme.FolderIcon(), colDim, func() { open(p.Path) }
					if p.Kind != world.KindDir {
						icon, tone, tap = theme.NewColoredResource(theme.HomeIcon(), theme.ColorNamePrimary), colGreen, func() { choose(p.Path) }
					}
					rows.Add(newPress(pad(container.NewBorder(nil, nil, widget.NewIcon(icon), tag(idioma.T(p.Kind), 12, tone, false),
						pad(newLine(show(p.Label), 14, colText, p.Kind != world.KindDir), 0, 8)), 7, 10), tap))
				}
				switch {
				case err != nil:
					rows.Add(notice(idioma.T("No se puede abrir esa carpeta: ")+err.Error(), colRed))
				case len(found) == 0:
					empty := idioma.T("Aquí no hay carpetas ni archivos .zip.")
					if files {
						empty = idioma.T("Aquí no hay carpetas ni archivos que sirvan.")
					}
					rows.Add(pad(hint(empty), 8, 8))
				}
				rows.Refresh()
				scroll.ScrollToTop()
			})
		})
	}
	up = button(idioma.T("Subir"), theme.MoveUpIcon(), func() { open(filepath.Dir(dir)) })

	starts := world.Places(world.Place{Path: u.app.BackupsDir(), Label: idioma.T("Copias de esta app")})
	if files {
		starts = world.Places()
		slices.SortStableFunc(starts, func(a, b world.Place) int { // suelen estar en Descargas
			switch {
			case a.Label == b.Label:
				return 0
			case a.Label == idioma.T("Descargas"):
				return -1
			case b.Label == idioma.T("Descargas"):
				return 1
			}
			return 0
		})
	}
	for i, p := range starts {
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
	path.SetPlaceHolder(idioma.T("O pega aquí la ruta de la carpeta o del .zip"))
	if files {
		path.SetPlaceHolder(idioma.T("O pega aquí la ruta del archivo"))
	}
	path.OnSubmitted = func(s string) {
		if strings.TrimSpace(s) != "" {
			choose(s)
		}
	}
	body := container.NewBorder(hint(help),
		container.NewBorder(nil, nil, nil, button(idioma.T("Abrir"), nil, func() { path.OnSubmitted(path.Text) }), path),
		fixedWidth(212, pad(container.NewVScroll(places), 8, 0)), nil,
		pad(container.NewBorder(container.NewBorder(nil, nil, nil, up, centerV(where)), nil, nil, nil, pad(scroll, 6, 0)), 8, 10))
	m = u.modal(title, 720, fixedHeight(430, body), button(idioma.T("Cancelar"), nil, func() { m.close() }))
	if len(tabs) > 0 {
		tabs[0].tap()
	}
}
