// Package cli es el menu interactivo de terminal.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/galleto/Minecraft-LAN-Mode/internal/config"
	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/lan"
	"github.com/galleto/Minecraft-LAN-Mode/internal/provider"
	"github.com/galleto/Minecraft-LAN-Mode/internal/sysinfo"
)

const shutdownTimeout = 90 * time.Second

// errQuit sale de todos los menus: Ctrl+C, terminal cerrada o fin de la entrada.
var errQuit = errors.New("salir")

type ui struct {
	ctx   context.Context
	app   *core.App
	lines <-chan string
	out   io.Writer
	tty   bool
}

// Run muestra el menu hasta que el usuario sale y despues apaga todo.
// release devuelve Ctrl+C a su efecto normal durante el apagado.
func Run(ctx context.Context, release func(), app *core.App, in io.Reader, out io.Writer) error {
	lines := make(chan string)
	go func() {
		defer close(lines)
		r := bufio.NewReader(in)
		for {
			l, err := r.ReadString('\n')
			if l != "" {
				lines <- strings.TrimSpace(l)
			}
			if err != nil {
				return
			}
		}
	}()
	u := &ui{ctx: ctx, app: app, lines: lines, out: out}
	if f, ok := out.(*os.File); ok {
		if st, err := f.Stat(); err == nil {
			u.tty = st.Mode()&os.ModeCharDevice != 0
		}
	}
	u.say("\nMinecraft LAN Mode (by Galleto)\nServidores en: %s", app.DataDir())
	err := u.mainMenu()
	release()
	if app.Active() {
		u.say("\nGuardando y apagando los servidores. No cierres esta ventana...")
		if err := app.Shutdown(shutdownTimeout); err != nil {
			return err
		}
		u.say("Todo guardado.")
	}
	if errors.Is(err, errQuit) {
		return nil
	}
	return err
}

func (u *ui) say(format string, a ...any) { fmt.Fprintf(u.out, format+"\n", a...) }

func (u *ui) fail(err error) { u.say("  ! %s", err) }

func (u *ui) ask(prompt string) (string, error) {
	fmt.Fprint(u.out, prompt)
	select {
	case <-u.ctx.Done():
		return "", errQuit
	case l, ok := <-u.lines:
		if !ok {
			return "", errQuit
		}
		return l, nil
	}
}

func (u *ui) askDefault(prompt, def string) (string, error) {
	l, err := u.ask(fmt.Sprintf("%s [%s]: ", prompt, def))
	if l == "" {
		l = def
	}
	return l, err
}

func (u *ui) yesNo(prompt string, def bool) (bool, error) {
	hint := map[bool]string{true: "S/n", false: "s/N"}[def]
	for {
		l, err := u.ask(fmt.Sprintf("%s (%s): ", prompt, hint))
		if err != nil {
			return false, err
		}
		switch strings.ToLower(l) {
		case "":
			return def, nil
		case "s", "si", "sí":
			return true, nil
		case "n", "no":
			return false, nil
		}
		u.say("  Responde s o n.")
	}
}

func (u *ui) number(prompt string, def int) (int, error) {
	for {
		l, err := u.askDefault(prompt, strconv.Itoa(def))
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(l); err == nil {
			return n, nil
		}
		u.say("  Escribe un número.")
	}
}

func (u *ui) choose(prompt string, opts []core.Option, def string) (string, error) {
	for i, o := range opts {
		u.say("  %d) %s", i+1, o.Label)
	}
	for {
		l, err := u.askDefault(prompt, core.Label(opts, def))
		if err != nil {
			return "", err
		}
		if n, err := strconv.Atoi(l); err == nil && n >= 1 && n <= len(opts) {
			return opts[n-1].Value, nil
		}
		for _, o := range opts {
			if strings.EqualFold(l, o.Label) {
				return o.Value, nil
			}
		}
		u.say("  Elige un número de la lista.")
	}
}

func onOff(b bool) string { return map[bool]string{true: "sí", false: "no"}[b] }

func (u *ui) mainMenu() error {
	for {
		servers := u.app.Servers()
		u.say("\n--- Servidores ---")
		if len(servers) == 0 {
			u.say("  Todavía no hay ninguno. Escribe c para crear el primero.")
		}
		for i, s := range servers {
			v := s.Snapshot()
			u.say("  %d) %s | %s %s | %s", i+1, v.Name, providerName(v.Provider), v.Version, v.State)
		}
		u.say("  c) Crear servidor\n  s) Salir")
		l, err := u.ask("> ")
		if err != nil {
			return err
		}
		switch l = strings.ToLower(l); l {
		case "":
		case "s":
			return errQuit
		case "c":
			s, err := u.create()
			if err != nil {
				return err
			}
			if s == nil {
				continue
			}
			start, err := u.yesNo("¿Iniciarlo ahora?", true)
			if err != nil {
				return err
			}
			if start {
				if err := u.start(s); err != nil {
					return err
				}
			}
			if err := u.serverMenu(s); err != nil {
				return err
			}
		default:
			n, err := strconv.Atoi(l)
			if err != nil || n < 1 || n > len(servers) {
				u.say("  Esa opción no existe.")
				continue
			}
			if err := u.serverMenu(servers[n-1]); err != nil {
				return err
			}
		}
	}
}

func providerName(id string) string {
	if p, err := provider.Get(id); err == nil {
		return p.Name()
	}
	return id
}

// create devuelve nil sin error si el usuario cancela o algo se puede reintentar.
func (u *ui) create() (*core.Server, error) {
	prov := provider.All()[0]
	u.say("\n--- Crear servidor %s ---\nPulsa Enter para aceptar lo que sale entre corchetes.", prov.Name())
	set := core.DefaultSettings()
	_, set.RAMMB = sysinfo.ServerRAM(sysinfo.MemoryMB())
	set.Port = u.app.FreePort()

	var err error
	if set.Name, err = u.askDefault("Nombre", set.Name); err != nil {
		return nil, err
	}
	version, err := u.pickVersion(prov)
	if err != nil || version == "" {
		return nil, err
	}
	if set.NonPremium, err = u.yesNo("¿Permitir no premium?", true); err != nil {
		return nil, err
	}
	if set.NonPremium {
		u.say("  Aviso: %s", core.NonPremiumWarning)
	}
	more, err := u.yesNo("¿Cambiar más ajustes (modo, dificultad, RAM, semilla...)?", false)
	if err != nil {
		return nil, err
	}
	if more {
		if set, _, err = u.editSettings(set, false); err != nil {
			return nil, err
		}
	}
	u.say("\nMinecraft exige aceptar su EULA: %s", config.EULAURL)
	eula, err := u.yesNo("¿La has leído y la aceptas?", false)
	if err != nil {
		return nil, err
	}
	if !eula {
		u.say("  Sin aceptar la EULA no se puede crear el servidor.")
		return nil, nil
	}
	s, err := u.app.Create(core.CreateOptions{Settings: set, Provider: prov.ID(), Version: version, AcceptEULA: eula})
	if err != nil {
		u.fail(err)
		return nil, nil
	}
	u.say("  Servidor creado.")
	return s, nil
}

func (u *ui) pickVersion(p provider.Provider) (string, error) {
	u.say("Buscando versiones...")
	all, err := p.Versions(u.ctx, true)
	if err != nil {
		if u.ctx.Err() != nil {
			return "", errQuit
		}
		u.fail(err)
		return "", nil
	}
	latest := ""
	for _, v := range all {
		if !v.Snapshot {
			latest = v.ID
			break
		}
	}
	for {
		l, err := u.askDefault("Versión (\"lista\" o \"snapshots\" para verlas)", latest)
		if err != nil {
			return "", err
		}
		switch strings.ToLower(l) {
		case "lista", "snapshots":
			var ids []string
			for _, v := range all {
				if v.Snapshot == (strings.ToLower(l) == "snapshots") {
					ids = append(ids, v.ID)
				}
			}
			const most = 60
			extra := ""
			if len(ids) > most {
				extra = fmt.Sprintf("  ... y %d anteriores", len(ids)-most)
				ids = ids[:most]
			}
			u.say("  %s%s", strings.Join(ids, "  "), extra)
			continue
		}
		for _, v := range all {
			if v.ID == l {
				return l, nil
			}
		}
		u.say("  La versión %q no está en la lista.", l)
	}
}

func (u *ui) serverMenu(s *core.Server) error {
	for {
		v := s.Snapshot()
		u.say("\n--- %s | %s %s | %s ---", v.Name, providerName(v.Provider), v.Version, v.State)
		if v.Err != nil {
			u.fail(v.Err)
		}
		if v.State == core.Running {
			u.showAddress(v.Port)
			u.say("  Jugando: %s", playerList(v.Players))
		}
		power := "Iniciar"
		if v.State != core.Stopped {
			power = "Detener"
		}
		u.say("  1) %s\n  2) Consola\n  3) Jugadores\n  4) Ajustes\n  5) Volver", power)
		l, err := u.ask("> ")
		if err != nil {
			return err
		}
		switch l {
		case "1":
			if s.Snapshot().State == core.Stopped {
				err = u.start(s)
			} else {
				err = u.stop(s)
			}
		case "2":
			err = u.console(s)
		case "3":
			err = u.players(s)
		case "4":
			err = u.settings(s)
		case "5":
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (u *ui) showAddress(port int) {
	ips := lan.Addresses()
	if len(ips) == 0 {
		u.say("  Sin red: conecta este equipo al WiFi o por cable.")
	}
	for _, ip := range ips {
		u.say("  Tus amigos entran con:  %s:%d", ip, port)
	}
	u.say("  Tú, en este equipo:     localhost:%d", port)
}

func playerList(p []string) string {
	if len(p) == 0 {
		return "nadie todavía"
	}
	return strings.Join(p, ", ")
}

// watch recibe los avisos de un servidor hasta que se llama a la funcion devuelta.
func (u *ui) watch(s *core.Server) (<-chan core.Event, func()) {
	ch := make(chan core.Event, 1024)
	cancel := u.app.Subscribe(func(e core.Event) {
		if e.Server == s {
			select {
			case ch <- e:
			default: // la terminal va muy lenta: el registro completo sigue en Log()
			}
		}
	})
	return ch, cancel
}

func (u *ui) start(s *core.Server) error {
	events, cancel := u.watch(s)
	defer cancel()
	err := s.Start()
	var busy *core.PortBusyError
	if errors.As(err, &busy) {
		u.fail(err)
		port := u.app.FreePort()
		ok, aerr := u.yesNo(fmt.Sprintf("¿Cambiar este servidor al puerto %d, que está libre?", port), true)
		if aerr != nil {
			return aerr
		}
		if !ok {
			return nil
		}
		set, serr := s.Settings()
		if serr == nil {
			set.Port = port
			_, serr = s.UpdateSettings(set)
		}
		if serr != nil {
			u.fail(serr)
			return nil
		}
		err = s.Start()
	}
	if err != nil {
		u.fail(err)
		return nil
	}
	u.say("Iniciando. Escribe c y Enter para cancelar.")
	return u.wait(s, events, core.Running)
}

func (u *ui) stop(s *core.Server) error {
	events, cancel := u.watch(s)
	defer cancel()
	if err := s.Stop(); err != nil {
		u.fail(err)
		return nil
	}
	return u.wait(s, events, core.Stopped)
}

// wait muestra el progreso hasta que el servidor llega a want o se apaga.
func (u *ui) wait(s *core.Server, events <-chan core.Event, want core.State) error {
	last := ""
	tick := time.NewTicker(500 * time.Millisecond) // por si se descarto algun evento
	defer tick.Stop()
	for {
		v := s.Snapshot()
		if v.State == want || v.State == core.Stopped {
			u.endProgress(last)
			if v.Err != nil {
				u.fail(v.Err)
				u.tail(s, 8)
			} else if v.Message != "" {
				u.say("  %s.", v.Message) // por ejemplo, "Cancelado"
			} else {
				u.say("  %s.", v.State)
			}
			return nil
		}
		last = u.progress(v, last)
		select {
		case <-u.ctx.Done():
			return errQuit
		case l, ok := <-u.lines:
			if !ok {
				return errQuit
			}
			if strings.EqualFold(l, "c") && want == core.Running {
				if err := s.Stop(); err != nil {
					u.fail(err)
				}
				want = core.Stopped
			}
		case <-events:
		case <-tick.C:
		}
	}
}

func (u *ui) tail(s *core.Server, n int) {
	log := s.Log()
	for _, l := range log[max(0, len(log)-n):] {
		u.say("    %s", l)
	}
}

func (u *ui) progress(v core.Snapshot, last string) string {
	text := v.Message + "..."
	if v.Total > 0 {
		pct := int(v.Done * 100 / v.Total)
		if !u.tty {
			pct = pct / 25 * 25 // sin terminal real no se puede reescribir la linea
			text = fmt.Sprintf("%s %d %%", v.Message, pct)
		} else {
			text = fmt.Sprintf("[%-20s] %3d %%  %s (%d de %d MB)",
				strings.Repeat("#", pct/5), pct, v.Message, v.Done>>20, v.Total>>20)
		}
	}
	if text == last {
		return last
	}
	if u.tty {
		fmt.Fprintf(u.out, "\r\033[K  %s", text)
	} else {
		u.say("  %s", text)
	}
	return text
}

func (u *ui) endProgress(last string) {
	if u.tty && last != "" {
		fmt.Fprint(u.out, "\r\033[K")
	}
}

func (u *ui) console(s *core.Server) error {
	events, cancel := u.watch(s)
	defer cancel()
	u.say("\n--- Consola: escribe comandos de Minecraft, o \"menu\" para volver ---")
	u.tail(s, 20)
	if s.Snapshot().State == core.Stopped {
		u.say("  El servidor está apagado.")
		return nil
	}
	for {
		select {
		case <-u.ctx.Done():
			return errQuit
		case e := <-events:
			if e.Kind == core.EventLog {
				u.say("%s", e.Line)
			} else if s.Snapshot().State == core.Stopped {
				u.say("  El servidor se apagó.")
				return nil
			}
		case l, ok := <-u.lines:
			switch {
			case !ok:
				return errQuit
			case strings.EqualFold(l, "menu"):
				return nil
			case l != "":
				if err := s.Command(l); err != nil {
					u.fail(err)
				}
			}
		}
	}
}

func (u *ui) players(s *core.Server) error {
	actions := []struct {
		label  string
		action core.PlayerAction
	}{
		{"Hacer admin (op)", core.Op}, {"Quitar admin", core.Deop},
		{"Expulsar (kick)", core.Kick}, {"Bloquear (ban)", core.Ban}, {"Desbloquear", core.Pardon},
		{"Añadir a la whitelist", core.WhitelistAdd}, {"Quitar de la whitelist", core.WhitelistRemove},
	}
	for {
		if s.Snapshot().State != core.Running {
			u.say("  Inicia el servidor para gestionar jugadores.")
			return nil
		}
		set, err := s.Settings()
		if err != nil {
			u.fail(err)
			return nil
		}
		u.say("\n--- Jugando: %s ---", playerList(s.Snapshot().Players))
		for i, a := range actions {
			u.say("  %d) %s", i+1, a.label)
		}
		u.say("  8) Whitelist: %s (cambiar)\n  9) Volver", onOff(set.Whitelist))
		l, err := u.ask("> ")
		if err != nil {
			return err
		}
		n, _ := strconv.Atoi(l)
		events, cancel := u.watch(s)
		switch {
		case n >= 1 && n <= len(actions):
			a := actions[n-1].action
			if a == core.Op && set.NonPremium {
				u.say("  Aviso: en modo no premium, cualquiera que use ese nombre será admin.")
			}
			name, aerr := u.ask("Nombre del jugador (Enter para cancelar): ")
			if aerr != nil {
				cancel()
				return aerr
			}
			if name != "" {
				if err := s.Player(a, name); err != nil {
					u.fail(err)
				} else {
					u.reply(events)
				}
			}
		case n == 8:
			if err := s.SetWhitelist(!set.Whitelist); err != nil {
				u.fail(err)
			} else {
				u.reply(events)
			}
		case n == 9:
			cancel()
			return nil
		}
		cancel()
	}
}

// reply enseña lo que contesta el servidor justo despues de un comando.
func (u *ui) reply(events <-chan core.Event) {
	limit := time.After(1500 * time.Millisecond)
	for {
		select {
		case e := <-events:
			if e.Kind == core.EventLog {
				u.say("  %s", e.Line)
			}
		case <-limit:
			return
		}
	}
}

func (u *ui) settings(s *core.Server) error {
	if s.Snapshot().State != core.Stopped {
		u.say("  Detén el servidor para cambiar los ajustes.")
		return nil
	}
	old, err := s.Settings()
	if err != nil {
		u.fail(err)
		return nil
	}
	set, save, err := u.editSettings(old, s.HasWorld())
	if err != nil || !save || set == old {
		return err
	}
	if s.HasWorld() && set.NonPremium != old.NonPremium {
		u.say("  Aviso: al cambiar entre premium y no premium, los jugadores pueden perder su\n" +
			"  inventario y su posición. Antes se hará una copia del mundo.")
		ok, err := u.yesNo("¿Continuar?", false)
		if err != nil || !ok {
			return err
		}
	}
	path, err := s.UpdateSettings(set)
	if path != "" {
		u.say("  Copia del mundo: %s", path)
	}
	if err != nil {
		u.fail(err)
		return nil
	}
	u.say("  Ajustes guardados.")
	return nil
}

func (u *ui) editSettings(set core.Settings, hasWorld bool) (core.Settings, bool, error) {
	original := set
	for {
		seed := set.Seed
		if seed == "" {
			seed = "al azar"
		}
		u.say("\n--- Ajustes ---")
		u.say("  1) Nombre: %s", set.Name)
		u.say("  2) Modo de juego: %s", core.Label(core.Gamemodes, set.Gamemode))
		u.say("  3) Dificultad: %s", core.Label(core.Difficulties, set.Difficulty))
		u.say("  4) Máximo de jugadores: %d", set.MaxPlayers)
		u.say("  5) PvP: %s", onOff(set.PvP))
		u.say("  6) Permitir no premium: %s", onOff(set.NonPremium))
		u.say("  7) Whitelist: %s", onOff(set.Whitelist))
		u.say("  8) RAM: %d MB", set.RAMMB)
		u.say("  9) Puerto: %d", set.Port)
		if !hasWorld {
			u.say(" 10) Semilla: %s", seed)
			u.say(" 11) Tipo de mundo: %s", core.Label(core.WorldTypes, set.WorldType))
		}
		u.say("  g) Guardar\n  x) Descartar")
		l, err := u.ask("> ")
		if err != nil {
			return original, false, err
		}
		if hasWorld && (l == "10" || l == "11") {
			continue
		}
		switch strings.ToLower(l) {
		case "1":
			set.Name, err = u.askDefault("Nombre", set.Name)
		case "2":
			set.Gamemode, err = u.choose("Modo", core.Gamemodes, set.Gamemode)
		case "3":
			set.Difficulty, err = u.choose("Dificultad", core.Difficulties, set.Difficulty)
		case "4":
			set.MaxPlayers, err = u.number("Máximo de jugadores", set.MaxPlayers)
		case "5":
			set.PvP = !set.PvP
		case "6":
			if set.NonPremium = !set.NonPremium; set.NonPremium {
				u.say("  Aviso: %s", core.NonPremiumWarning)
			}
		case "7":
			set.Whitelist = !set.Whitelist
		case "8":
			most, _ := sysinfo.ServerRAM(sysinfo.MemoryMB())
			var n int
			n, err = u.number(fmt.Sprintf("RAM en MB (de 1024 a %d)", most), set.RAMMB)
			if err == nil && (n < 1024 || n > most) {
				u.say("  Tiene que estar entre 1024 y %d MB.", most)
			} else if err == nil {
				set.RAMMB = n
			}
		case "9":
			set.Port, err = u.number("Puerto", set.Port)
		case "10":
			set.Seed, err = u.ask("Semilla (Enter para una al azar): ")
		case "11":
			set.WorldType, err = u.choose("Tipo de mundo", core.WorldTypes, set.WorldType)
		case "g":
			if verr := set.Validate(); verr != nil {
				u.fail(verr)
				continue
			}
			return set, true, nil
		case "x":
			return original, false, nil
		}
		if err != nil {
			return original, false, err
		}
	}
}
