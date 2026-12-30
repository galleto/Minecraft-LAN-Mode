package core

import (
	"crypto/md5"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/config"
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
	if strings.HasPrefix(name, ".") { // de Bedrock: su identificador lo da Xbox
		switch a {
		case WhitelistAdd, WhitelistRemove, Op, Ban:
			if !s.hasJoined(name) {
				return fmt.Errorf("%s tiene que entrar al servidor al menos una vez antes; si la whitelist está activa, apágala un momento", name)
			}
		}
		return s.Command(string(a) + " " + name)
	}
	if set.NonPremium {
		switch a {
		case WhitelistAdd, WhitelistRemove:
			if s.Snapshot().State != Running {
				return errors.New("el servidor tiene que estar en línea")
			}
			if err := s.editWhitelist(name, a == WhitelistAdd); err != nil {
				return err
			}
			return s.Command("whitelist reload")
		case Op, Ban:
			if !s.hasJoined(name) {
				return fmt.Errorf("%s tiene que entrar al servidor al menos una vez antes (escribe el nombre igual que en el juego, con sus mayúsculas)", name)
			}
		}
	}
	return s.Command(string(a) + " " + name)
}

func (s *Server) editWhitelist(name string, add bool) error {
	path := filepath.Join(s.dir, "whitelist.json")
	list, err := readPlayers(path)
	if err != nil {
		return err
	}
	// Se quita cualquier entrada del mismo nombre, incluidas las mal escritas.
	list = slices.DeleteFunc(list, func(e playerEntry) bool { return strings.EqualFold(e.Name, name) })
	if add {
		list = append(list, playerEntry{offlineUUID(name), name})
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteAtomic(path, b)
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
	list := []playerEntry{}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return list, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &list)
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer %s: %w", filepath.Base(path), err)
	}
	return list, nil
}

// offlineUUID calcula el identificador que da Minecraft a un jugador no premium.
func offlineUUID(name string) string {
	h := md5.Sum([]byte("OfflinePlayer:" + name))
	h[6] = h[6]&0x0f | 0x30
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:])
}
