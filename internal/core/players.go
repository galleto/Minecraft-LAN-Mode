package core

import (
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// PlayerAction es un comando que se aplica a un jugador.
type PlayerAction string

const (
	Op              PlayerAction = "op"
	Deop            PlayerAction = "deop"
	Kick            PlayerAction = "kick"
	Ban             PlayerAction = "ban"
	Pardon          PlayerAction = "pardon"
	WhitelistAdd    PlayerAction = "whitelist add"
	WhitelistRemove PlayerAction = "whitelist remove"
)

type playerEntry struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// Player aplica una accion a un jugador con el servidor en linea.
//
// En modo no premium, Minecraft identifica a cada jugador por su nombre exacto,
// pero sus comandos buscan el nombre en minusculas o usan el identificador de la
// cuenta premium que se llame igual. Quien ya ha entrado se resuelve bien; para
// los demas la whitelist se escribe aqui y el resto de acciones se rechaza.
func (s *Server) Player(a PlayerAction, name string) error {
	if err := s.CheckPlayer(name); err != nil {
		return err
	}
	if err := s.player(a, name); err != nil {
		return err
	}
	return s.decided(a, name)
}

func (s *Server) player(a PlayerAction, name string) error {
	if s.pure() {
		return s.bedrockPlayer(a, name)
	}
	if err := CheckPlayerName(name); err != nil {
		return err
	}
	set, err := s.Settings()
	if err != nil {
		return err
	}
	if id := s.knownID(name); id != "" && a == WhitelistAdd { // acaba de intentarlo: se sabe quien es
		if err := s.editWhitelist(name, id, true); err != nil {
			return err
		}
		return s.Command("whitelist reload")
	}
	if a == Ban && set.Whitelist && !s.hasJoined(name) && (set.NonPremium || name[0] == '.') {
		return s.block(name)
	}
	if strings.HasPrefix(name, ".") { // de Bedrock: su identificador lo da Xbox
		switch a {
		case WhitelistAdd, WhitelistRemove, Op, Ban:
			if !s.hasJoined(name) {
				return fmt.Errorf(idioma.T("%s tiene que entrar al servidor al menos una vez antes, aunque la whitelist no lo deje pasar"), name)
			}
		}
		return s.Command(string(a) + " " + name)
	}
	if set.NonPremium {
		switch a {
		case WhitelistAdd, WhitelistRemove:
			state := s.Snapshot().State
			if state != Running && state != Sleeping {
				return errors.New(idioma.T("el servidor tiene que estar en línea"))
			}
			if err := s.editWhitelist(name, offlineUUID(name), a == WhitelistAdd); err != nil {
				return err
			}
			if state == Sleeping {
				return nil // la lee al despertar
			}
			return s.Command("whitelist reload")
		case Op, Ban:
			if !s.hasJoined(name) {
				return fmt.Errorf(idioma.T("%s tiene que entrar al servidor al menos una vez antes (escribe el nombre igual que en el juego, con sus mayúsculas)"), name)
			}
		}
	}
	return s.Command(string(a) + " " + name)
}

func (s *Server) editWhitelist(name, id string, add bool) error {
	path := filepath.Join(s.dir, "whitelist.json")
	list, err := readPlayers(path)
	if err != nil {
		return err
	}
	// Se quita cualquier entrada del mismo nombre, incluidas las mal escritas.
	list = slices.DeleteFunc(list, func(e playerEntry) bool { return strings.EqualFold(e.Name, name) })
	if add {
		list = append(list, playerEntry{id, name})
	}
	return writeList(path, list)
}

func (s *Server) hasJoined(name string) bool {
	if slices.Contains(s.Snapshot().Players, name) {
		return true
	}
	// Un error al leer solo impide confirmar que ha entrado.
	known, _ := readPlayers(filepath.Join(s.dir, "usercache.json"))
	// Cuenta la primera entrada con ese nombre, que es la que usa Minecraft.
	i := slices.IndexFunc(known, func(e playerEntry) bool { return strings.EqualFold(e.Name, name) })
	if strings.HasPrefix(name, ".") {
		return i >= 0 && strings.HasPrefix(known[i].UUID, "00000000-0000-0000-")
	}
	return i >= 0 && known[i].UUID == offlineUUID(name)
}

func readPlayers(path string) ([]playerEntry, error) {
	return readList[playerEntry](path)
}

func readIfExists(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return b, err
}

// offlineUUID calcula el identificador que da Minecraft a un jugador no premium.
func offlineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:])
}
