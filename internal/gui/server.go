package gui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

var localAddresses = lan.Addresses // las capturas del README enseñan otra

const (
	playersIndex = 2
	addonsIndex  = 5 // pestaña de plugins o mods
)

// serverPage es todo lo de un servidor: cabecera con el boton grande y pestañas.
type serverPage struct {
	u    *ui
	srv  *core.Server
	root fyne.CanvasObject

	scene       *scene
	name, state *line
	dot         *canvas.Circle
	power       *bigButton

	tabs    []*press
	labels  []*line
	content *fyne.Container
	tab     int

	panel    *panelTab
	console  *consoleView
	players  *playersTab
	settings *settingsTab
	backups  *backupsTab
	addons   *addonsTab

	last core.State
}

func newServerPage(u *ui, s *core.Server) *serverPage {
	p := &serverPage{u: u, srv: s, last: s.Snapshot().State}
	p.scene = newScene(s.Snapshot().ID)
	p.name = newLine("", 27, rgb(0xFFFFFF), true)
	p.state = newLine("", 14, rgb(0xFFFFFF), true)
	d, holder := dot(colDim)
	p.dot = d
	p.power = newBigButton(188, p.toggle)
	info := centerV(vbox(6, p.name, container.NewBorder(nil, nil, holder, nil, pad(p.state, 0, 8))))
	header := fixedHeight(132, container.NewStack(p.scene, pad(container.NewBorder(nil, nil, nil, container.NewCenter(p.power.btn), info), 0, 24)))

	p.panel = newPanelTab(p)
	p.console = newConsoleView(u, s, func() { u.detach(s) })
	p.players = newPlayersTab(p)
	p.settings = newSettingsTab(p)
	p.backups = newBackupsTab(p)
	p.addons = newAddonsTab(p)

	bar := hbox(4)
	for i, t := range []string{idioma.T("Panel"), idioma.T("Consola"), idioma.T("Jugadores"), idioma.T("Ajustes"), idioma.T("Copias"), addonsTitle(s.Snapshot().Provider)} {
		l := tag(t, 14, colDim, true)
		b := newPress(pad(l, 9, 16), func() { p.open(i) })
		p.tabs, p.labels = append(p.tabs, b), append(p.labels, l)
		bar.Add(b)
	}
	visible(p.tabs[addonsIndex], !s.Snapshot().Pure())
	p.content = container.NewStack()
	p.root = pad(container.NewBorder(vbox(12, header, container.NewHBox(container.NewStack(box(colCard, 12), pad(bar, 4, 4)))), nil, nil, nil, pad(p.content, 12, 0)), 20, 24)
	p.open(0)
	return p
}

func fixedHeight(h float32, o fyne.CanvasObject) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(0, h))
	return container.NewStack(r, o)
}

func (p *serverPage) open(i int) {
	p.tab = i
	for j, t := range p.tabs {
		t.fill = color.Transparent
		c := colDim
		if j == i {
			t.fill, c = colRaised, colText
		}
		p.labels[j].set(p.labels[j].full, c)
		t.Refresh()
	}
	roots := []fyne.CanvasObject{p.panel.root, p.console.root, p.players.root, p.settings.root, p.backups.root, p.addons.root}
	p.content.Objects = []fyne.CanvasObject{roots[i]}
	p.content.Refresh()
	p.refresh()
	if i == 4 {
		p.backups.load()
	}
	if i == 1 {
		p.u.win.Canvas().Focus(p.console.input)
	}
}

func (p *serverPage) toggle() {
	switch p.srv.Snapshot().State {
	case core.Stopped:
		p.u.start(p.srv)
	case core.Stopping:
		p.u.ask(idioma.T("¿Forzar el apagado?"), idioma.T("El servidor aún está guardando. Si lo fuerzas, puede perderse lo último que se haya jugado."), idioma.T("Forzar apagado"), true, func() {
			if err := p.srv.Kill(); err != nil {
				p.u.fail(err)
			}
		})
	default:
		if n := len(p.srv.Snapshot().Players); n > 0 {
			who := idioma.T("Hay una persona jugando")
			if n > 1 {
				who = fmt.Sprintf(idioma.T("Hay %d personas jugando"), n)
			}
			p.u.ask(idioma.T("¿Detener el servidor?"), who+idioma.T(". Se guardará el mundo y saldrá del juego."), idioma.T("Detener"), true, p.stop)
			return
		}
		p.stop()
	}
}

func (p *serverPage) stop() {
	if err := p.srv.Stop(); err != nil {
		p.u.fail(err)
	}
}

// reload relee los ajustes del disco.
func (p *serverPage) reload() {
	p.settings.load()
	p.panel.load()
	p.players.load()
}

func (p *serverPage) refresh() { p.paint(p.srv.Snapshot()) }

func (p *serverPage) paint(v core.Snapshot) {
	p.scene.set(moodOf(v))
	p.name.set(v.Name, rgb(0xFFFFFF))
	p.state.set(v.State.String()+"  ·  "+providerName(v.Provider)+" "+v.Version, rgb(0xFFFFFF))
	if c := stateColor(v); p.dot.FillColor != c {
		p.dot.FillColor = c
		p.dot.Refresh()
	}
	switch v.State {
	case core.Stopped:
		p.power.set("green", idioma.T("Iniciar"), theme.MediaPlayIcon())
	case core.Working:
		p.power.set("gold", idioma.T("Cancelar"), theme.CancelIcon())
	case core.Stopping:
		p.power.set("gold", idioma.T("Guardando…"), theme.DocumentSaveIcon())
	default:
		p.power.set("red", idioma.T("Detener"), theme.MediaStopIcon())
	}
	if title := addonsTitle(v.Provider); p.labels[addonsIndex].full != title {
		p.labels[addonsIndex].set(title, p.labels[addonsIndex].text.Color)
		p.root.Refresh()
	}
	players, tone := idioma.T("Jugadores"), colDim
	if n := len(v.Knocks); n > 0 {
		players = fmt.Sprintf(idioma.T("Jugadores (%d)"), n)
	}
	if p.tab == playersIndex {
		tone = colText
	} else if len(v.Knocks) > 0 {
		tone = colGold
	}
	if l := p.labels[playersIndex]; l.full != players || l.text.Color != tone {
		l.set(players, tone)
		p.root.Refresh()
	}
	if v.State != p.last {
		p.last = v.State
		p.reload()
		p.checkWall()
	}
	switch p.tab {
	case 0:
		p.panel.refresh(v)
	case 1:
		p.console.pull()
	case 2:
		p.players.refresh(v)
	case 4:
		p.backups.refresh(v)
	case addonsIndex:
		p.addons.refresh(v)
	}
}

func providerName(id string) string {
	if p, err := provider.Get(id); err == nil {
		return p.Name()
	}
	return id
}

// panelTab es el resumen: que pasa ahora, como entrar y quien juega.
type panelTab struct {
	p    *serverPage
	root fyne.CanvasObject

	activity       *fyne.Container
	message, count *line
	bar            *widget.ProgressBar
	busy           *widget.ProgressBarInfinite
	problem        *fyne.Container
	problemText    string

	addrTitle, addr, local, others *line
	address, home                  fyne.CanvasObject // la direccion en grande, o chica si es a distancia
	homeAddr, homePhone            *line
	copyBtn                        *widget.Button

	names                             *fyne.Container
	shown                             string
	max, port                         int
	playing                           *line
	version, mode, diff, ram, account *line
	change, changeType                *widget.Button
	wall                              *fyne.Container
	seen                              *line
	bedrock                           fyne.CanvasObject
	bedrockAddr                       *line
	bedrockPort                       int
	bedrockOn                         bool
	offer                             *fyne.Container
	offerBtn                          *widget.Button
	offerHelp                         *line
	canOffer                          bool
	modsHint                          fyne.CanvasObject
	warning                           fyne.CanvasObject
	far                               *farCard
	door                              *fyne.Container // alguien espera, o la lista esta vacia
	doorText                          string
	listOn                            bool
}

func newPanelTab(p *serverPage) *panelTab {
	t := &panelTab{p: p}
	t.message, t.count = newLine("", 14, colText, true), tag("", 12, colDim, false)
	t.bar, t.busy = newBar(), widget.NewProgressBarInfinite()
	t.activity = card(vbox(10, container.NewBorder(nil, nil, nil, t.count, t.message), slim(container.NewStack(t.bar, t.busy))))
	t.problem = container.NewStack()
	t.problem.Hide()

	t.addrTitle = newLine(idioma.T("Tus amigos entran con"), 13, colDim, false)
	t.addr = newLine("", 30, colText, true)
	t.addr.text.TextStyle.Monospace = true
	t.local, t.others = newLine("", 13, colDim, false), newLine("", 13, colDim, false)
	t.seen = newLine(idioma.T("En Minecraft: Multijugador > Conexión directa"), 13, colDim, false)
	t.seen.Hide()
	t.wall = container.NewStack()
	t.wall.Hide()
	t.copyBtn = primary(idioma.T("Copiar"), theme.ContentCopyIcon(), func() {
		t.p.u.fy.Clipboard().SetContent(t.addr.full)
		t.copyBtn.SetText(idioma.T("¡Copiada!"))
		t.p.u.toast(idioma.T("Dirección copiada: ")+t.addr.full+idioma.T(". Pégasela a tus amigos."), false)
	})
	t.address = card(container.NewBorder(nil, nil, nil, centerV(t.copyBtn), vbox(4, t.addrTitle, t.addr, t.seen, t.local, t.others)))

	t.homeAddr, t.homePhone = newLine("", 13, colText, true), newLine("", 12, colDim, false)
	t.home = card(container.NewBorder(nil, nil, nil, centerV(button(idioma.T("Copiar"), theme.ContentCopyIcon(), func() {
		t.p.u.fy.Clipboard().SetContent(t.addr.full)
		t.p.u.toast(idioma.T("Copiada. ")+idioma.T(core.FarNotIt), false)
	})), vbox(2, newLine(idioma.T(core.FarMine), 12, colDim, false), t.homeAddr, t.homePhone, newLine(idioma.T(core.FarNotIt), 11, colDim, false))))
	t.home.Hide()

	t.bedrockAddr = newLine("", 20, colText, true)
	t.bedrock = card(vbox(6, newLine(idioma.T("Desde celular, tablet o Minecraft para Windows"), 13, colDim, false), t.bedrockAddr,
		flush(para(idioma.T(core.BedrockHow))), hint(idioma.T(core.BedrockConsoles))))
	t.bedrock.Hide()
	t.offerBtn = button(idioma.T("Dejarlos entrar"), nil, t.letBedrockIn)
	t.offerHelp = newLine("", 12, colDim, false)
	t.offer = card(container.NewBorder(nil, nil, nil, centerV(t.offerBtn), centerV(vbox(1, newLine(idioma.T(core.AddBedrock), 14, colText, true), t.offerHelp))))
	t.offer.Hide()
	t.modsHint = card(container.NewBorder(nil, nil, nil, centerV(button(idioma.T("Ver los mods"), nil, func() { t.p.open(addonsIndex) })),
		centerV(vbox(1, newLine(idioma.T("Tus amigos necesitan los mismos mods"), 14, colText, true), newLine(idioma.T("Pásaselos en un archivo antes de que entren"), 12, colDim, false)))))
	t.modsHint.Hide()

	t.playing, t.names = newLine(idioma.T("Jugando ahora"), 16, colText, true), vbox(6)
	t.version, t.mode, t.diff = newLine("", 14, colText, false), newLine("", 14, colText, false), newLine("", 14, colText, false)
	t.ram, t.account = newLine("", 14, colText, false), newLine("", 14, colText, false)
	t.change = button(idioma.T("Cambiar versión"), nil, func() { t.p.changeVersion() })
	t.changeType = button(idioma.T("Cambiar tipo"), nil, func() { t.p.changeType() })
	fact := func(name string, v fyne.CanvasObject, extra fyne.CanvasObject) fyne.CanvasObject {
		return container.NewBorder(nil, nil, fixedWidth(92, centerV(newLine(name, 13, colDim, false))), extra, centerV(v))
	}
	facts := card(vbox(9, newLine(idioma.T("Detalles"), 16, colText, true),
		fact(idioma.T("Versión"), t.version, nil), fact(idioma.T("Modo"), t.mode, nil), fact(idioma.T("Dificultad"), t.diff, nil), fact(idioma.T("Memoria"), t.ram, nil), fact(idioma.T("Cuentas"), t.account, nil), hbox(6, t.changeType, t.change)))
	t.warning = notice(idioma.T(core.NonPremiumWarning), colGold)
	t.far = newFarCard(p)
	t.door = container.NewStack()
	t.door.Hide()
	t.root = container.NewVScroll(vbox(12, t.activity, t.problem, t.door, t.wall, t.far.root, t.address, t.home, t.modsHint, t.bedrock, t.offer,
		container.New(columns{12}, card(vbox(10, t.playing, t.names)), facts), t.warning))
	t.shown = "-"
	t.load()
	return t
}

func (t *panelTab) load() {
	set, err := t.p.srv.Settings()
	if err != nil {
		return
	}
	t.max, t.port, t.bedrockOn, t.bedrockPort = set.MaxPlayers, set.Port, set.Bedrock, set.BedrockPort
	if t.bedrockPort == 0 {
		t.bedrockPort = core.DefaultBedrockPort
	}
	t.canOffer, t.listOn = t.p.srv.CanOfferBedrock(), set.Whitelist
	_, mods := t.p.srv.FriendMods()
	visible(t.modsHint, mods)
	t.mode.set(core.Label(core.Gamemodes, set.Gamemode), colText)
	t.diff.set(core.Label(core.Difficulties, set.Difficulty), colText)
	t.ram.set(gigas(set.RAMMB), colText)
	account := idioma.T("Solo premium")
	if set.NonPremium {
		account = idioma.T("Premium y no premium")
	}
	if t.p.srv.Snapshot().Pure() {
		account = idioma.T("De Microsoft, gratuitas")
		t.ram.set(idioma.T("La que necesite"), colText)
	}
	t.account.set(account, colText)
	visible(t.warning, set.NonPremium && !set.Remote) // a distancia lo cuida el portero
}

func (t *panelTab) letBedrockIn() {
	t.p.u.ask(idioma.T(core.AddBedrock), t.p.srv.BedrockAskText(), idioma.T("Dejarlos entrar"), false, func() {
		if err := t.p.srv.LetBedrockIn(); err != nil {
			t.p.u.fail(err)
		}
	})
}

func gigas(mb int) string {
	return strings.TrimSuffix(strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64), ".0") + " GB"
}

func visible(o fyne.CanvasObject, on bool) {
	if o.Visible() != on {
		if on {
			o.Show()
		} else {
			o.Hide()
		}
	}
}

func (t *panelTab) refresh(v core.Snapshot) {
	working := v.State != core.Stopped && v.State != core.Running && v.State != core.Sleeping || v.Saving
	if t.activity.Visible() != working {
		visible(t.activity, working)
		t.root.Refresh()
	}
	if working {
		message := v.Message
		if v.Saving {
			message = idioma.T("Copiando el mundo, sin parar el juego")
		}
		t.message.set(message+"…", colText)
		known := v.Total > 0
		visible(t.bar, known)
		spin(t.busy, !known)
		count := ""
		if known {
			t.bar.SetValue(float64(v.Done) / float64(v.Total))
			count = core.Size(v.Done) + idioma.T(" de ") + core.Size(v.Total)
		}
		t.count.set(count, colDim)
	} else {
		spin(t.busy, false)
	}

	problem := ""
	color := colRed
	switch {
	case v.State == core.Sleeping:
		problem, color = v.Message, colSky
	case v.State == core.Running && core.FellText(v) != "":
		problem, color = core.FellText(v), colGold
	case v.State != core.Stopped:
	case v.Err != nil:
		problem = capital(v.Err.Error()) + "."
	case v.Message != "":
		problem, color = v.Message, colSky
	}
	if problem != t.problemText {
		t.problemText = problem
		t.problem.Objects = nil
		if problem != "" {
			var extra []fyne.CanvasObject
			if v.Err != nil || v.State == core.Running {
				extra = append(extra, container.NewHBox(button(idioma.T("Ver la consola"), nil, func() { t.p.open(1) }), button(idioma.T("Reportar"), nil, func() { t.p.u.report(t.p.srv) })))
			}
			if v.State == core.Sleeping {
				extra = append(extra, container.NewHBox(button(idioma.T(core.WakeNow), nil, func() { t.p.u.start(t.p.srv) })))
			}
			t.problem.Add(notice(problem, color, extra...))
		}
		visible(t.problem, problem != "")
		t.root.Refresh()
	}

	door := ""
	if text := waiting(v); text != "" {
		door = text + "."
	} else if v.State == core.Running && t.listOn {
		if names, err := t.p.srv.Allowed(); err == nil && len(names) == 0 {
			door = idioma.T(core.ListEmpty)
		}
	}
	if door != t.doorText {
		t.doorText = door
		t.door.Objects = nil
		if door != "" {
			t.door.Add(notice(door, colGold, container.NewHBox(primary(idioma.T("Ir a Jugadores"), nil, func() { t.p.open(playersIndex) }))))
		}
		visible(t.door, door != "")
		t.root.Refresh()
	}

	if t.far.refresh(v) {
		t.root.Refresh()
	}
	ips := localAddresses()
	online := v.State == core.Running
	title, addr, others := idioma.T("Tus amigos entrarán con"), idioma.T("Sin red"), ""
	if online {
		title = idioma.T("Tus amigos entran con")
	}
	full := func(ip string) string {
		if v.Pure() {
			return ip // el puerto se escribe aparte
		}
		return fmt.Sprintf("%s:%d", ip, t.port)
	}
	if len(ips) > 0 {
		addr = full(ips[0])
		if len(ips) > 1 {
			var o []string
			for _, ip := range ips[1:] {
				o = append(o, full(ip))
			}
			others = idioma.T("Si no les funciona: ") + strings.Join(o, idioma.T(" o "))
		}
	} else {
		title = idioma.T("Conecta este equipo al WiFi o por cable")
	}
	if addr != t.addr.full {
		t.copyBtn.SetText(idioma.T("Copiar"))
	}
	t.addrTitle.set(title, colDim)
	c := colText
	if online {
		c = colGreen
	}
	t.addr.set(addr, c)
	if v.Pure() {
		t.local.set(fmt.Sprintf(idioma.T("Puerto: %d"), t.port), colText)
		t.seen.set(idioma.T(core.BedrockHow), colDim)
	} else {
		t.local.set(fmt.Sprintf(idioma.T("Tú, en este equipo: localhost:%d"), t.port), colDim)
	}
	t.others.set(others, colDim)
	visible(t.others, others != "")
	if show := v.Remote && len(ips) > 0; t.home.Visible() != show || t.address.Visible() == v.Remote {
		visible(t.home, show)
		visible(t.address, !v.Remote)
		t.root.Refresh()
	}
	if v.Remote && len(ips) > 0 {
		mine, phone := addr, ""
		if v.Pure() {
			mine = core.BedrockAddress(ips[0], t.port)
		} else if t.bedrockOn {
			phone = idioma.T("Desde tu celular: ") + core.BedrockAddress(ips[0], t.bedrockPort)
		}
		t.homeAddr.set(mine, colText)
		t.homePhone.set(phone, colDim)
		visible(t.homePhone, phone != "")
	}
	if len(ips) > 0 != !t.copyBtn.Disabled() {
		if len(ips) > 0 {
			t.copyBtn.Enable()
		} else {
			t.copyBtn.Disable()
		}
	}

	if len(ips) > 0 {
		t.bedrockAddr.set(core.BedrockAddress(ips[0], t.bedrockPort), c)
	}
	if show := t.canOffer; t.offer.Visible() != show {
		visible(t.offer, show)
		t.root.Refresh()
	}
	help := idioma.T(core.BedrockShort) + idioma.T(", en el mismo mundo")
	if v.State != core.Stopped {
		help = idioma.T("Detén el servidor para activarlo")
		t.offerBtn.Disable()
	} else {
		t.offerBtn.Enable()
	}
	t.offerHelp.set(help, colDim)
	if show := t.bedrockOn && len(ips) > 0 && !v.Remote; t.bedrock.Visible() != show {
		visible(t.bedrock, show)
		t.root.Refresh()
	}

	t.version.set(providerName(v.Provider)+" "+v.Version, colText)
	visible(t.change, v.State == core.Stopped && !v.Pure())
	visible(t.changeType, v.State == core.Stopped && !v.Pure())
	if show := online && len(ips) > 0; t.seen.Visible() != show {
		visible(t.seen, show)
		t.root.Refresh()
	}
	t.playing.set(fmt.Sprintf(idioma.T("Jugando ahora  %d de %d"), len(v.Players), t.max), colText)
	key := fmt.Sprint(v.State, v.Players)
	if key != t.shown {
		t.shown = key
		t.names.Objects = nil
		for _, n := range v.Players {
			t.names.Add(container.NewBorder(nil, nil, avatar(n, 24), nil, pad(centerV(newLine(n, 14, colText, false)), 0, 8)))
		}
		if len(v.Players) == 0 {
			text := idioma.T("Todavía no hay nadie. Pásales la dirección a tus amigos.")
			if v.Remote {
				text = idioma.T("Todavía no hay nadie. Mándales la invitación a tus amigos.")
			}
			switch v.State {
			case core.Stopped:
				text = idioma.T("Inicia el servidor para que puedan entrar.")
			case core.Working, core.Starting:
				text = idioma.T("En un momento podrán entrar.")
			case core.Sleeping:
				text = idioma.T("Nadie juega, así que está descansando.")
			case core.Stopping:
				text = idioma.T("El servidor se está apagando.")
			}
			t.names.Add(hint(text))
		}
		t.names.Refresh()
	}
}

// avatar es una cara cuadrada con color propio para cada nombre.
func avatar(name string, size float32) fyne.CanvasObject {
	tones := []color.NRGBA{rgb(0x74C850), rgb(0x86C3EC), rgb(0xF0B849), rgb(0xE58FB1), rgb(0xB79CF0), rgb(0x6FD0B9), rgb(0xE8936A)}
	h := 0
	for _, r := range name {
		h = h*31 + int(r)
	}
	bg := box(tones[uint(h)%uint(len(tones))], size/6)
	bg.SetMinSize(fyne.NewSize(size, size))
	first := []rune(strings.TrimPrefix(name, ".") + "?")[:1] // los de Bedrock llevan un punto
	letter := canvas.NewText(strings.ToUpper(string(first)), colInk)
	letter.TextStyle.Bold = true
	letter.TextSize = size * .55
	return container.NewCenter(container.NewStack(bg, container.NewCenter(letter)))
}

func (p *serverPage) changeVersion() {
	v := p.srv.Snapshot()
	prov, err := provider.Get(v.Provider)
	if err != nil {
		p.u.fail(err)
		return
	}
	p.u.pickVersion(prov, v.Version, func(to string) { p.confirmChange(prov, to) })
}

// changeType elige Vanilla, Paper o Fabric y mantiene la version si existe en el.
func (p *serverPage) changeType() {
	v := p.srv.Snapshot()
	rows := vbox(8)
	var m *modal
	for _, style := range provider.Styles() {
		rows.Add(vbox(1, newLine(style.Name, 15, colText, true), hint(style.World)))
		for i, id := range style.Types {
			x, err := provider.Get(id)
			if err != nil {
				continue
			}
			title := x.Name()
			if i == 0 && len(style.Types) > 1 {
				title += idioma.T(" · recomendado")
			}
			rows.Add(choiceCard(title, x.About(), nil, x.ID() == v.Provider, func() {
				m.close()
				if x.ID() == v.Provider {
					p.u.toast(idioma.T("El servidor ya es de tipo ")+x.Name(), false)
					return
				}
				p.toType(x)
			}))
		}
	}
	m = p.u.modal(idioma.T("Tipo de servidor"), 560, fixedHeight(440, container.NewVScroll(pad(vbox(8, flush(para(idioma.T(core.TypesText))), rows), 1, 6))), button(idioma.T("Cancelar"), nil, func() { m.close() }))
}

// toType propone pasar a otro tipo de servidor, a ser posible en la misma version.
func (p *serverPage) toType(x provider.Provider) {
	v := p.srv.Snapshot()
	if v.State != core.Stopped {
		p.u.toast(idioma.T("Detén el servidor para cambiar su tipo"), true)
		return
	}
	wait := p.u.modal(idioma.T("Buscando versiones de ")+x.Name(), 380, slim(widget.NewProgressBarInfinite()))
	p.u.loadVersions(x, func(all []provider.Version, err error) {
		wait.close()
		if err != nil {
			p.u.fail(err)
		} else if _, ok := provider.Find(all, v.Version); ok {
			p.confirmChange(x, v.Version)
		} else {
			p.u.toast(x.Name()+idioma.T(" no tiene la versión ")+v.Version+idioma.T(": elige otra"), false)
			p.u.pickVersion(x, v.Version, func(to string) { p.confirmChange(x, to) })
		}
	})
}

func (p *serverPage) confirmChange(prov provider.Provider, to string) {
	v := p.srv.Snapshot()
	if prov.ID() == "vanilla" && v.Provider == prov.ID() && to == v.Version {
		p.u.toast(idioma.T("El servidor ya usa la versión ")+to, false)
		return
	}
	c := p.srv.DescribeChange(p.u.versions[prov.ID()], prov, to)
	body := vbox(12, flush(para(c.Text)))
	for _, r := range c.Risks {
		body.Add(notice(r, colGold))
	}
	p.u.askWith(c.Title, body, c.Button, c.Older, func() {
		if err := p.srv.Change(prov, to); err != nil {
			p.u.fail(err)
		}
	})
}

func isSnapshot(all []provider.Version, id string) bool {
	for _, x := range all {
		if x.ID == id {
			return x.Snapshot
		}
	}
	return false
}

// delete confirma el borrado; por defecto guarda antes una copia del mundo.
func (p *serverPage) delete() {
	u, s := p.u, p.srv
	name := s.Snapshot().Name
	keep := s.HasWorld()
	loss := notice(idioma.T("Sin copia, el mundo se pierde para siempre."), colRed)
	loss.Hide()
	body := vbox(12, flush(para(idioma.T("Vas a eliminar «")+name+idioma.T("»: se borran el servidor y su mundo de este equipo. No se puede deshacer."))))
	if keep {
		body.Add(container.NewBorder(nil, nil, nil, centerV(newToggle(true, func(on bool) { keep = on; visible(loss, !on) })),
			vbox(0, newLine(idioma.T("Guardar antes una copia del mundo"), 14, colText, true), newLine(idioma.T("Queda en la carpeta backups de la app"), 12, colDim, false))))
		body.Add(loss)
	}
	var m *modal
	m = u.modal(idioma.T("Eliminar servidor"), 500, body, button(idioma.T("Cancelar"), nil, func() { m.close() }),
		danger(idioma.T("Eliminar para siempre"), theme.DeleteIcon(), func() {
			m.close()
			u.async(func() {
				path, err := u.app.Delete(s, keep)
				fyne.Do(func() {
					u.refresh()
					switch {
					case err != nil:
						u.fail(err)
					case path != "":
						u.toast(idioma.T("Servidor eliminado. Copia del mundo: ")+path, false)
					default:
						u.toast(idioma.T("Servidor eliminado"), false)
					}
				})
			})
		}))
}
