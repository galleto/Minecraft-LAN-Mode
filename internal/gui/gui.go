package gui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"net/url"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
	"github.com/galleto/CraftEnCasa/internal/update"
	"github.com/galleto/CraftEnCasa/internal/version"
)

const (
	appTitle        = "CraftEnCasa"
	shutdownTimeout = 90 * time.Second
)

// ui es la ventana principal. Todo se toca desde el hilo de Fyne; lo que tarda va
// en async y vuelve con fyne.Do.
type ui struct {
	remote remoteTest // prueba de conexion abierta; nil si no hay
	fy     fyne.App
	app    *core.App
	win    fyne.Window
	async  func(func())
	// launch inicia un servidor recien creado; las pruebas lo sustituyen.
	launch func(*core.Server)

	versions map[string][]provider.Version // por tipo de servidor

	side     *fyne.Container
	sideRows []*sideRow
	newRow   *press
	body     *fyne.Container
	selected *core.Server // nil: pagina de crear
	pages    map[*core.Server]*serverPage
	create   *createPage
	consoles map[*core.Server]*consoleWindow
	told     map[*core.Server]map[string]bool // de quien ya se aviso
	farWas   map[*core.Server]farSeen

	toastBox  *fyne.Container
	layers    *fyne.Container
	toastID   int
	modals    []*modal
	quitting  bool
	stopWatch func()

	newTag    string // version nueva que se ofrece; vacio si no hay
	release   release
	updateRow *fyne.Container
	restart   bool // al cerrar, abrir la version recien puesta
}

// Run abre la ventana y vuelve al cerrarla, con todos los servidores apagados.
func Run(a *core.App, warnings []error) error {
	fy := app.NewWithID("io.github.galleto.minecraft-lan-mode")
	u := newUI(fy, a, nil, func(fn func()) { go fn() })
	u.watch()
	if len(warnings) > 0 {
		u.toast(errors.Join(warnings...).Error(), true)
	}
	u.win.CenterOnScreen()
	u.win.ShowAndRun()
	u.stopWatch()
	err := a.Shutdown(shutdownTimeout) // por si se cerro sin pasar por quit
	if u.restart {
		err = errors.Join(err, update.Restart())
	}
	return err
}

// newUI recibe las versiones ya conocidas (nil para preguntarlas) y como ejecutar lo
// que tarda.
func newUI(fy fyne.App, a *core.App, versions map[string][]provider.Version, async func(func())) *ui {
	fy.Settings().SetTheme(lanTheme{})
	fy.SetIcon(appIcon)
	if versions == nil {
		versions = map[string][]provider.Version{}
	}
	u := &ui{fy: fy, app: a, versions: versions, async: async, stopWatch: func() {},
		pages: map[*core.Server]*serverPage{}, consoles: map[*core.Server]*consoleWindow{}, told: map[*core.Server]map[string]bool{}, farWas: map[*core.Server]farSeen{}}
	u.launch = u.start
	u.win = fy.NewWindow(appTitle)
	u.win.SetMaster()
	u.win.SetPadded(false)
	u.build()
	u.win.Resize(fitSize(screenArea()))
	u.win.SetCloseIntercept(u.quit)
	u.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		if len(uris) > 0 && len(u.modals) == 0 && !u.dropped(uris[0].Path()) {
			u.openCreate()
			u.create.load(uris[0].Path())
		}
	})
	u.win.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape && len(u.modals) > 0 {
			if m := u.modals[len(u.modals)-1]; m.canClose {
				m.close()
			}
		}
	})
	if s := a.Servers(); len(s) > 0 {
		u.open(s[0])
	} else {
		u.openCreate()
	}
	return u
}

// watch refresca la pantalla cuando algo cambia, como mucho diez veces por segundo:
// un servidor puede escribir cientos de lineas de golpe.
func (u *ui) watch() {
	dirty := make(chan struct{}, 1)
	done := make(chan struct{})
	cancel := u.app.Subscribe(func(core.Event) {
		select {
		case dirty <- struct{}{}:
		default:
		}
	})
	go func() {
		for {
			select {
			case <-dirty:
				fyne.Do(u.refresh)
				time.Sleep(100 * time.Millisecond)
			case <-done:
				return
			}
		}
	}()
	go u.seekUpdates(done)
	u.stopWatch = func() { cancel(); close(done) }
}

func (u *ui) build() {
	u.side = vbox(4)
	author, taste := newLine(version.Author(), 12, colCreamD, false), newLine("", 12, colGold, true)
	taste.Hide()
	brand := container.NewBorder(nil, nil, secretLogo(52, taste), nil,
		pad(centerV(vbox(-1, newLine("CraftEnCasa", 15, colCream, true), author, taste)), 0, 9))

	plus := newLine(idioma.T("Nuevo servidor"), 14, colGreen, true)
	u.newRow = newPress(pad(container.NewBorder(nil, nil, container.NewCenter(widget.NewIcon(theme.NewColoredResource(theme.ContentAddIcon(), theme.ColorNamePrimary))), nil, pad(plus, 0, 8)), 12, 12), u.openCreate)
	u.newRow.stroke = colLine
	u.newRow.radius = 10
	u.newRow.hover = colRaised

	// Solo iconos: el nombre sale debajo al pasar el mouse o con el teclado.
	about := newLine("", 11, colCreamD, false)
	about.text.Alignment = fyne.TextAlignCenter
	icon := func(name string, img fyne.CanvasObject, tap func()) *press {
		p := newPress(pad(img, 6, 8), tap)
		p.hover = colRaised
		p.hint = func(on bool) {
			if on {
				about.set(name, colCreamD)
			} else if about.full == name {
				about.set("", colCreamD)
			}
		}
		return p
	}
	site := func(name, address string) *press {
		img := canvas.NewImageFromResource(siteIcons[name])
		img.FillMode = canvas.ImageFillContain
		img.SetMinSize(fyne.NewSize(22, 22))
		return icon(name, img, func() {
			to, err := url.Parse(address)
			if err == nil {
				err = u.fy.OpenURL(to)
			}
			if err != nil {
				u.fail(err)
			}
		})
	}
	language := newPress(centerV(pad(tag(idioma.Other(), 12, colGreen, true), 5, 10)), u.switchLanguage)
	language.hover = colRaised
	links := hbox(4,
		site("GitHub", version.GitHub),
		icon(idioma.T("Reportar un problema"), pixels(drawBitten(), 22), func() { u.report(u.selected) }),
		site("Discord", version.Discord),
		language)
	u.updateRow = container.NewStack()
	u.updateRow.Hide()
	if u.release != nil {
		u.updateRow.Objects = []fyne.CanvasObject{u.newUpdateRow()}
		u.updateRow.Show()
	}
	foot := vbox(4, u.updateRow, pad(u.newRow, 0, 0), container.NewCenter(links), about)

	side := container.NewStack(canvas.NewRectangle(colSide),
		pad(container.NewBorder(pad(brand, 4, 4), foot, nil, nil, pad(container.NewVScroll(u.side), 14, 0)), 14, 12))
	u.body = container.NewStack()
	u.toastBox = container.NewStack()
	u.layers = container.NewStack(canvas.NewRectangle(colBack), u.body, container.NewBorder(nil, pad(u.toastBox, 16, 24), nil, nil))
	u.win.SetContent(container.New(onResize{func(fyne.Size) {
		for _, m := range u.modals {
			m.center()
		}
	}}, container.New(sidebar{262}, side, u.layers)))
}

type sideRow struct {
	srv       *core.Server
	row       *press
	dot       *canvas.Circle
	name, sub *line
}

func (u *ui) newSideRow(s *core.Server) *sideRow {
	r := &sideRow{srv: s, name: newLine("", 14, colCream, true), sub: newLine("", 12, colCreamD, false)}
	d, holder := dot(colDim)
	r.dot = d
	r.row = newPress(pad(container.NewBorder(nil, nil, holder, placeMark(s.Snapshot().Remote), pad(vbox(1, r.name, r.sub), 0, 10)), 9, 12), func() { u.open(s) })
	r.row.radius = 10
	r.row.hover = alpha(colCard, 150)
	return r
}

func (u *ui) refresh() {
	servers := u.app.Servers()
	same := len(servers) == len(u.sideRows)
	for i := 0; same && i < len(servers); i++ {
		same = u.sideRows[i].srv == servers[i]
	}
	if !same {
		u.sideRows = nil
		u.side.Objects = nil
		for _, s := range servers {
			r := u.newSideRow(s)
			u.sideRows = append(u.sideRows, r)
			u.side.Add(r.row)
		}
		u.side.Refresh()
	}
	for _, r := range u.sideRows {
		v := r.srv.Snapshot()
		c := stateColor(v)
		if r.dot.FillColor != c {
			r.dot.FillColor = c
			r.dot.Refresh()
		}
		r.name.set(v.Name, colCream)
		sub := v.State.String() + " · " + v.Version
		if v.State == core.Running && len(v.Players) > 0 {
			sub = fmt.Sprintf(idioma.T("%s · %d jugando"), v.State, len(v.Players))
		}
		tone := colCreamD
		if text := waiting(v); text != "" {
			sub, tone = text, colGold
		}
		r.sub.set(sub, tone)
		u.announce(r.srv, v)
		fill := color.Color(color.Transparent)
		if r.srv == u.selected {
			fill = colCard
		}
		if r.row.fill != fill {
			r.row.fill = fill
			r.row.Refresh()
		}
	}
	for s, w := range u.consoles {
		if u.app.Has(s) {
			w.view.pull()
		} else {
			w.win.Close()
		}
	}
	for s := range u.pages {
		if !u.app.Has(s) {
			delete(u.pages, s)
			if u.selected == s {
				u.selected = nil
				if len(servers) > 0 {
					u.open(servers[0])
				} else {
					u.openCreate()
				}
			}
		}
	}
	if p := u.pages[u.selected]; p != nil {
		p.refresh()
	}
}

// waiting cuenta quien espera a que lo acepten.
func waiting(v core.Snapshot) string {
	switch n := len(v.Knocks); {
	case n == 0:
		return ""
	case n == 1 && v.Knocks[0].Name != "":
		return v.Knocks[0].Name + idioma.T(" quiere entrar")
	case n == 1:
		return idioma.T("Alguien quiere entrar")
	default:
		return fmt.Sprintf(idioma.T("%d quieren entrar"), n)
	}
}

// announce avisa una sola vez de cada persona, tambien fuera de la ventana.
func (u *ui) announce(s *core.Server, v core.Snapshot) {
	was := u.farWas[s]
	switch {
	case v.FarSoon && !was.soon:
		u.alert(core.FarSoonText(v))
	case v.FarAddress != "" && was.address != "" && v.FarAddress != was.address:
		u.alert(fmt.Sprintf(idioma.T("Cambió la dirección de %s. Mándales otra vez la invitación a tus amigos de lejos."), v.Name))
	}
	u.farWas[s] = farSeen{v.FarAddress, v.FarSoon}
	old := u.told[s]
	now := map[string]bool{}
	for _, k := range v.Knocks {
		now[k.Name] = true
		if old[k.Name] {
			continue
		}
		who := k.Name
		if who == "" {
			who = idioma.T("Alguien")
		}
		text := who + idioma.T(" quiere entrar a ") + v.Name + idioma.T(". Decide en Jugadores.")
		u.alert(text)
	}
	u.told[s] = now
}

// farSeen es lo ultimo que se vio de la entrada a distancia, para avisar solo de los cambios.
type farSeen struct {
	address string
	soon    bool
}

// alert avisa tambien fuera de la ventana.
func (u *ui) alert(text string) {
	u.toast(text, false)
	u.fy.SendNotification(fyne.NewNotification("CraftEnCasa", text))
}

func (u *ui) open(s *core.Server) {
	p := u.pages[s]
	if p == nil {
		p = newServerPage(u, s)
		u.pages[s] = p
	}
	u.selected = s
	u.show(p.root)
}

func (u *ui) openCreate() {
	if u.create == nil {
		u.create = newCreatePage(u)
	}
	u.selected = nil
	u.show(u.create.root)
	u.create.focus()
}

func (u *ui) show(o fyne.CanvasObject) {
	u.newRow.fill = colCard
	if u.selected == nil {
		u.newRow.fill = colRaised
	}
	u.newRow.Refresh()
	u.body.Objects = []fyne.CanvasObject{o}
	u.body.Refresh()
	u.refresh()
}

// toast muestra un aviso breve abajo.
func (u *ui) toast(text string, bad bool) {
	c := colGreen
	var icon fyne.Resource = theme.NewColoredResource(theme.ConfirmIcon(), theme.ColorNamePrimary)
	if bad {
		c, icon = colRed, theme.NewErrorThemedResource(theme.ErrorIcon())
	}
	u.toastID++
	id := u.toastID
	hide := func() { u.toastBox.Objects = nil; u.layers.Refresh() }
	bg := box(rgb(0x2E372E), 10)
	bg.StrokeColor, bg.StrokeWidth = alpha(c, 160), 1.5
	bg.Shadow = canvas.Shadow{Color: color.NRGBA{0, 0, 0, 120}, BlurRadius: 16}
	x := widget.NewButtonWithIcon("", theme.CancelIcon(), hide)
	x.Importance = widget.LowImportance
	u.toastBox.Objects = []fyne.CanvasObject{container.NewStack(bg,
		pad(container.NewBorder(nil, nil, container.NewCenter(widget.NewIcon(icon)), container.NewCenter(x), para(capital(text))), 4, 12))}
	u.layers.Refresh()
	wait := 6 * time.Second
	if bad || len(text) > 90 {
		wait = 12 * time.Second
	}
	time.AfterFunc(wait, func() {
		fyne.Do(func() {
			if u.toastID == id {
				hide()
			}
		})
	})
}

func (u *ui) fail(err error) { u.toast(err.Error(), true) }

func capital(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

// modal es un cuadro centrado sobre la ventana. Esc lo cierra si canClose.
type modal struct {
	u        *ui
	pop      *widget.PopUp
	canClose bool
	onClose  func()
}

func (u *ui) modal(title string, width float32, content fyne.CanvasObject, buttons ...fyne.CanvasObject) *modal {
	head := newLine(title, 20, colText, true)
	parts := container.NewBorder(head, nil, nil, nil, pad(content, 14, 0))
	if len(buttons) > 0 {
		row := hbox(8, append([]fyne.CanvasObject{layout.NewSpacer()}, buttons...)...)
		parts = container.NewBorder(head, row, nil, nil, pad(content, 14, 0))
	}
	m := &modal{u: u, canClose: true, pop: widget.NewModalPopUp(pad(parts, 16, 18), u.win.Canvas())}
	u.modals = append(u.modals, m)
	m.pop.Show()
	// La altura de un texto con saltos depende del ancho: hacen falta varias vueltas.
	for range 3 {
		m.pop.Resize(fyne.NewSize(width, m.pop.Content.MinSize().Height))
	}
	m.center()
	return m
}

func (m *modal) center() {
	w, s := m.u.win.Canvas().Size(), m.pop.Size()
	m.pop.Move(fyne.NewPos(max(0, (w.Width-s.Width)/2), max(0, (w.Height-s.Height)/2)))
}

func (m *modal) close() {
	for i, x := range m.u.modals {
		if x == m {
			m.u.modals = append(m.u.modals[:i:i], m.u.modals[i+1:]...)
			stopSpin(m.pop.Content)
			m.pop.Hide()
			if m.onClose != nil {
				m.onClose()
			}
			return
		}
	}
}

// ask pide confirmar. El boton de cancelar siempre esta primero.
func (u *ui) ask(title, text, yes string, dangerous bool, fn func()) *modal {
	return u.askWith(title, flush(para(text)), yes, dangerous, fn)
}

func (u *ui) askWith(title string, body fyne.CanvasObject, yes string, dangerous bool, fn func()) *modal {
	var m *modal
	ok := primary(yes, nil, func() { m.close(); fn() })
	if dangerous {
		ok.Importance = widget.DangerImportance
	}
	m = u.modal(title, 480, body, button(idioma.T("Cancelar"), nil, func() { m.close() }), ok)
	return m
}

func (u *ui) loadVersions(p provider.Provider, done func([]provider.Version, error)) {
	if all := u.versions[p.ID()]; all != nil {
		done(all, nil)
		return
	}
	u.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		all, err := p.Versions(ctx, true)
		fyne.Do(func() {
			if err == nil {
				u.versions[p.ID()] = all
			}
			done(all, err)
		})
	})
}

// start inicia un servidor y ofrece otro puerto si el suyo esta ocupado.
func (u *ui) start(s *core.Server) {
	err := s.Start()
	var busy *core.PortBusyError
	if !errors.As(err, &busy) {
		if err != nil {
			u.fail(err)
		}
		return
	}
	port := s.FreePort()
	u.ask(idioma.T("Puerto ocupado"), fmt.Sprintf(idioma.T("El puerto %d ya lo usa otro programa u otro servidor. El %d está libre."), busy.Port, port),
		fmt.Sprintf(idioma.T("Usar el puerto %d"), port), false, func() {
			set, err := s.Settings()
			if err == nil {
				set.Port = port
				_, err = s.UpdateSettings(set)
			}
			if err == nil {
				err = s.Start()
			}
			if err != nil {
				u.fail(err)
			}
			if p := u.pages[s]; p != nil {
				p.reload()
			}
		})
}

// switchLanguage cambia el idioma y vuelve a dibujar la ventana. Los servidores siguen igual.
func (u *ui) switchLanguage() {
	change := func() {
		if err := u.app.SwitchLanguage(); err != nil {
			u.fail(err)
			return
		}
		for _, w := range u.consoles {
			w.win.Close()
		}
		s := u.selected
		u.pages, u.create, u.sideRows = map[*core.Server]*serverPage{}, nil, nil
		u.build()
		if s != nil && u.app.Has(s) {
			u.open(s)
		} else {
			u.openCreate()
		}
	}
	if u.unsaved() {
		u.ask(idioma.T("Tienes cambios sin guardar"), idioma.T("Hay ajustes que no has guardado."), idioma.T("Descartar"), true, change)
		return
	}
	change()
}

func (u *ui) unsaved() bool {
	for _, p := range u.pages {
		if p.settings.dirty() {
			return true
		}
	}
	return false
}

func (u *ui) quit() {
	if u.quitting {
		return
	}
	active := u.app.Active()
	switch {
	case active:
		u.ask(idioma.T("¿Cerrar la app?"), idioma.T("Hay servidores encendidos o trabajando. Se guardarán los mundos y se apagarán; quien esté jugando saldrá."), idioma.T("Guardar y cerrar"), false, u.shutdown)
	case u.unsaved():
		u.ask(idioma.T("¿Cerrar la app?"), idioma.T("Hay ajustes que no has guardado."), idioma.T("Cerrar sin guardar"), true, u.shutdown)
	default:
		u.shutdown()
	}
}

func (u *ui) shutdown() {
	u.quitting = true
	remote := u.remote
	if u.app.Active() {
		m := u.modal(idioma.T("Guardando los mundos"), 420, vbox(12, flush(para(idioma.T("La app se cerrará sola al terminar."))), slim(widget.NewProgressBarInfinite())))
		m.canClose = false
	}
	u.async(func() {
		if remote != nil {
			remote.Close()
		}
		err := u.app.Shutdown(shutdownTimeout)
		if err != nil {
			fyne.LogError(idioma.T("Al apagar los servidores"), err)
		}
		fyne.Do(func() { u.win.Close() })
	})
}

// sidebar pone la barra a la izquierda y el resto al lado, sin hueco entre ellos.
type sidebar struct{ width float32 }

func (l sidebar) MinSize(o []fyne.CanvasObject) fyne.Size {
	m := o[1].MinSize()
	return fyne.NewSize(l.width+m.Width, max(m.Height, o[0].MinSize().Height))
}

func (l sidebar) Layout(o []fyne.CanvasObject, s fyne.Size) {
	o[0].Move(fyne.Position{})
	o[0].Resize(fyne.NewSize(l.width, s.Height))
	o[1].Move(fyne.NewPos(l.width, 0))
	o[1].Resize(fyne.NewSize(s.Width-l.width, s.Height))
}
