package core

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Quien puede entrar: la lista (whitelist), quien toco la puerta sin estar en ella y a quien
// ya no se quiere ver.

const (
	KnockTitle  = "Quieren entrar"
	KnockLet    = "Dejar entrar"
	KnockBlock  = "Bloquear"
	KnockNobody = "Alguien intentó entrar, pero no se pudo leer su nombre. Pídeselo y agrégalo abajo."
	KnockHelp   = "Acepta solo a quien conozcas. Si no sabes quién es, pregúntale antes a tus amigos."

	ListTitle  = "Tu lista"
	ListEmpty  = "Tu lista está vacía, así que todavía no puede entrar nadie, ni tú. Intenta entrar desde Minecraft: tu nombre saldrá aquí para que lo aceptes."
	ListOff    = "La whitelist está apagada: entra cualquiera que tenga la dirección. Enciéndela para elegir tú."
	ListNotYet = "Aún no ha entrado. Si no lo deja, revisa que su nombre esté bien escrito"

	maxKnocks = 12 // que nadie llene la pantalla
)

// Knock es alguien que intento entrar sin estar en la lista.
type Knock struct {
	Name string // vacio si no se pudo leer
	Far  bool   // vino de internet
	At   time.Time
	uuid string // el que dio el servidor; vacio si no se sabe
}

// KnockText lo cuenta en una linea.
func KnockText(k Knock) string {
	from := idioma.T("desde tu red")
	if k.Far {
		from = idioma.T("desde internet")
	}
	return idioma.T("Intentó entrar ") + from + idioma.T(" a las ") + k.At.Format("15:04")
}

// Allowed es alguien de la lista.
type Allowed struct {
	Name   string
	NotYet bool // en Bedrock: ninguna cuenta con ese nombre ha entrado
}

type bedrockAllowed struct {
	Name string `json:"name"`
	XUID string `json:"xuid"`
}

func (s *Server) bedrockList() ([]bedrockAllowed, error) {
	return readList[bedrockAllowed](filepath.Join(s.dir, "allowlist.json"))
}

// Allowed son los de la lista, por orden alfabetico.
func (s *Server) Allowed() ([]Allowed, error) {
	var out []Allowed
	if s.pure() {
		list, err := s.bedrockList()
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			out = append(out, Allowed{e.Name, e.XUID == ""})
		}
	} else {
		list, err := readPlayers(filepath.Join(s.dir, "whitelist.json"))
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			out = append(out, Allowed{Name: e.Name})
		}
	}
	slices.SortFunc(out, func(a, b Allowed) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// Blocked son los que no vuelven a avisar.
func (s *Server) Blocked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.profile.Blocked)
}

func has(list []string, name string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.EqualFold(x, name) })
}

// "Disconnecting Ana (/192.168.1.9:50000): You are not white-listed on this server!"
// Las versiones viejas escriben ahi toda la ficha del jugador.
var (
	refusedRE = regexp.MustCompile(logPrefix + `Disconnecting (?:[^ ]*GameProfile[^()]*name=)?(\.?[A-Za-z0-9_]{1,16})(?:,[^()]*)? \((.*)\): You are not white-?listed on this server`)
	uuidRE    = regexp.MustCompile(logPrefix + `UUID of player (\.?[A-Za-z0-9_]{1,16}) is ([0-9a-f-]{36})$`)
)

// watchDoor mira en la consola de Java a quien se rechazo. Con s.mu tomado.
func (s *Server) watchDoor(plain string) (changed bool) {
	if m := uuidRE.FindStringSubmatch(plain); m != nil {
		s.lastID = playerEntry{UUID: m[2], Name: m[1]}
		return false
	}
	m := refusedRE.FindStringSubmatch(plain)
	if m == nil {
		return false
	}
	k := Knock{Name: m[1]}
	if s.lastID.Name == k.Name {
		k.uuid = s.lastID.UUID
	}
	// Los de lejos pasan por el portero, que esta en este mismo equipo.
	if at, err := netip.ParseAddrPort(strings.TrimPrefix(m[2], "/")); err == nil && s.door != nil {
		ip := at.Addr().Unmap()
		k.Far = ip.IsLoopback() && s.door.Brought(int(at.Port())) || ip.IsGlobalUnicast() && !ip.IsPrivate()
	}
	return s.knock(k)
}

// knock apunta a quien intento entrar. Con s.mu tomado.
func (s *Server) knock(k Knock) (changed bool) {
	if has(s.profile.Blocked, k.Name) {
		return false
	}
	k.At = time.Now()
	if i := slices.IndexFunc(s.knocks, func(x Knock) bool { return strings.EqualFold(x.Name, k.Name) }); i >= 0 {
		s.knocks[i] = k
		return true
	}
	if len(s.knocks) >= maxKnocks {
		return false
	}
	s.knocks = append(s.knocks, k)
	return true
}

// bedrockKnock recibe del portero a quien llamo. El servidor de Bedrock no dice a quien
// rechaza, asi que se compara con la lista.
func (s *Server) bedrockKnock(name, xuid string, far bool) {
	if set, err := s.Settings(); err != nil || !set.Whitelist && !set.Remote {
		return // entra cualquiera
	}
	list, err := s.bedrockList()
	if err != nil || slices.ContainsFunc(list, func(e bedrockAllowed) bool {
		return name != "" && strings.EqualFold(e.Name, name) || xuid != "" && e.XUID == xuid
	}) {
		return
	}
	if checkGamertag(name) != nil {
		// Sin nombre no se sabe si estaba en la lista: se espera a ver si entra.
		in := len(s.Snapshot().Players)
		time.Sleep(nameless)
		if len(s.Snapshot().Players) > in {
			return
		}
		name = ""
	}
	s.mu.Lock()
	changed := s.state == Running && s.knock(Knock{Name: name, Far: far})
	s.mu.Unlock()
	if changed {
		s.changed()
	}
}

var nameless = 25 * time.Second // las pruebas lo acortan

// Forget quita un aviso sin decidir nada.
func (s *Server) Forget(name string) {
	s.mu.Lock()
	s.forget(name)
	s.mu.Unlock()
	s.changed()
}

func (s *Server) forget(name string) {
	s.knocks = slices.DeleteFunc(s.knocks, func(k Knock) bool { return strings.EqualFold(k.Name, name) })
}

// knownID es el identificador con el que el servidor acaba de rechazar a name.
func (s *Server) knownID(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.knocks {
		if k.Name == name {
			return k.uuid
		}
	}
	return ""
}

// decided apunta lo que se decidio con un jugador, una vez hecho.
func (s *Server) decided(a PlayerAction, name string) error {
	s.mu.Lock()
	p := s.profile
	keys := maps.Clone(p.Keys)
	drop := func() { maps.DeleteFunc(keys, func(n, _ string) bool { return strings.EqualFold(n, name) }) }
	unblock := func() {
		p.Blocked = slices.DeleteFunc(slices.Clone(p.Blocked), func(n string) bool { return strings.EqualFold(n, name) })
	}
	switch a {
	case WhitelistAdd, Pardon:
		unblock()
	case WhitelistRemove:
		drop()
	case Ban:
		drop()
		unblock()
		p.Blocked = append(p.Blocked, name)
	default:
		s.mu.Unlock()
		return nil
	}
	p.Keys = keys
	s.forget(name)
	s.mu.Unlock()
	err := s.saveProfile(p)
	s.changed()
	return err
}

// block saca a alguien de la lista y de la partida. Sin la lista no serviria de nada.
func (s *Server) block(name string) error {
	set, err := s.Settings()
	if err != nil {
		return err
	}
	if !set.Whitelist {
		return errors.New(idioma.T("para bloquear a ") + name + idioma.T(" enciende antes la whitelist"))
	}
	if s.Snapshot().State != Running {
		return errors.New(idioma.T("el servidor tiene que estar en línea"))
	}
	list, err := s.Allowed()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(e Allowed) bool { return strings.EqualFold(e.Name, name) }) {
		if err := s.player(WhitelistRemove, name); err != nil {
			return err
		}
	}
	if slices.Contains(s.Snapshot().Players, name) {
		return s.player(Kick, name)
	}
	return nil
}

func isOp(dir, name string) bool {
	list, err := readPlayers(filepath.Join(dir, "ops.json"))
	return err != nil || slices.ContainsFunc(list, func(e playerEntry) bool { return strings.EqualFold(e.Name, name) })
}

// checkFar decide quien pasa por el portero en Java no premium, donde cualquiera puede usar
// cualquier nombre: solo vale la direccion personal, y solo con el nombre de su dueño.
func (s *Server) checkFar(name, key string) (why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	owner := ""
	for n, k := range s.profile.Keys {
		if k == key && k != "" {
			owner = n
		}
	}
	const stranger = "Todavía no estás en la lista de este servidor.\n\nEl dueño ya puede ver que quieres entrar. Cuando te acepte, te mandará una dirección solo para ti."
	switch {
	case name == "" && owner == "":
		return idioma.T(stranger)
	case name == "":
		return ""
	case CheckPlayerName(name) != nil || name[0] == '.':
		return idioma.T("Ese nombre no sirve para este servidor.")
	case owner == "":
		if s.knock(Knock{Name: name, Far: true}) {
			go s.changed()
		}
		return idioma.T(stranger)
	case owner != name:
		return idioma.T("Esta dirección es solo para ") + owner + idioma.T(". Entra con ese nombre, igual de mayúsculas, o pide la tuya.")
	case isOp(s.dir, name):
		return idioma.T("Con cuentas no premium, un admin solo puede entrar desde la casa.")
	}
	return ""
}

// FriendInvite es la invitacion para alguien de la lista. En Java no premium lleva su
// direccion personal, que se crea la primera vez y ya no cambia.
func (s *Server) FriendInvite(name string) (string, error) {
	v := s.Snapshot()
	if v.FarAddress == "" {
		return "", errors.New(idioma.T("abre antes la entrada, en Panel"))
	}
	if name != "" && name[0] == '.' {
		return FarBedrockInvite(v), nil
	}
	if !v.FarPersonal {
		return FarInvite(v), nil
	}
	list, err := s.Allowed()
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(list, func(e Allowed) bool { return e.Name == name }) {
		return "", fmt.Errorf(idioma.T("agrega antes a %s a tu lista"), name)
	}
	if isOp(s.dir, name) {
		return "", fmt.Errorf(idioma.T("%s es admin, y con cuentas no premium los admins solo entran desde tu casa. Quítale el admin para invitarlo"), name)
	}
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	key := p.Keys[name]
	if key == "" {
		b := make([]byte, 10)
		rand.Read(b)
		key = strings.ToLower(base32.StdEncoding.EncodeToString(b))
		if p.Keys = maps.Clone(p.Keys); p.Keys == nil {
			p.Keys = map[string]string{}
		}
		p.Keys[name] = key
		if err := s.saveProfile(p); err != nil {
			return "", err
		}
	}
	return personalInvite(name, net.JoinHostPort(key+"."+v.FarAddress, strconv.Itoa(v.FarPort)), v.Version), nil
}

func readList[T any](path string) ([]T, error) {
	list := []T{}
	b, err := readIfExists(path)
	if err == nil && len(b) > 0 {
		err = json.Unmarshal(b, &list)
	}
	if err != nil {
		return nil, fmt.Errorf(idioma.T("no se pudo leer %s: %w"), filepath.Base(path), err)
	}
	return list, nil
}

func writeList(path string, list any) error {
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteAtomic(path, b)
}
