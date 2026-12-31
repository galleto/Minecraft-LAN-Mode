package world

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Donde esta cada cosa segun la version del mundo:
//
//	hasta 1.21.x   el dueño va dentro de level.dat (Data.Player);
//	               playerdata/, advancements/ y stats/
//	desde 26.1     level.dat solo tiene su id (Data.singleplayer_uuid);
//	               players/data/, players/advancements/ y players/stats/
//
// Un servidor nunca lee Data.Player: cada jugador necesita su propio archivo.
type layout struct{ data, advancements, stats string }

var (
	oldLayout = layout{"playerdata", "advancements", "stats"}
	newLayout = layout{"players/data", "players/advancements", "players/stats"}
)

func (w *World) layout() layout {
	if st, err := fs.Stat(w.fsys, newLayout.data); err == nil && st.IsDir() {
		return newLayout
	}
	return oldLayout
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (w *World) findOwner(data compound) error {
	if p := data.compound("Player"); len(p) > 0 {
		w.owner, w.id = p, playerID(p)
		// Sin su version, Minecraft trataria los datos como antiquisimos.
		if _, ok := p.get("DataVersion"); !ok && w.DataVersion > 0 {
			w.owner.set("DataVersion", tag{tagInt, int32(w.DataVersion)})
		}
	} else {
		t, _ := data.get("singleplayer_uuid")
		v, _ := t.value.([]int32)
		if w.id = formatID(v); w.id == "" {
			return nil // viene de un servidor: cada jugador ya tiene su archivo
		}
		p, err := w.readNBT(path.Join(w.layout().data, w.id+".dat"))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return errors.New(idioma.T("los datos del dueño del mundo están dañados"))
		}
		w.owner = p
	}
	w.HasOwner = true
	return nil
}

// playerID lee el id de los datos de un jugador en sus dos formatos.
func playerID(p compound) string {
	if t, ok := p.get("UUID"); ok {
		v, _ := t.value.([]int32)
		return formatID(v)
	}
	most, ok1 := p.get("UUIDMost") // antes de la 1.16
	least, ok2 := p.get("UUIDLeast")
	m, ok3 := most.value.(int64)
	l, ok4 := least.value.(int64)
	if !(ok1 && ok2 && ok3 && ok4) {
		return ""
	}
	return dashed(fmt.Sprintf("%016x%016x", uint64(m), uint64(l)))
}

func formatID(v []int32) string {
	if len(v) != 4 {
		return ""
	}
	return dashed(fmt.Sprintf("%08x%08x%08x%08x", uint32(v[0]), uint32(v[1]), uint32(v[2]), uint32(v[3])))
}

func dashed(h string) string {
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func setPlayerID(p *compound, id string) error {
	b, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil || len(b) != 16 {
		return fmt.Errorf(idioma.T("identificador de jugador no válido: %q"), id)
	}
	var v [4]int32
	for i := range v {
		v[i] = int32(uint32(b[i*4])<<24 | uint32(b[i*4+1])<<16 | uint32(b[i*4+2])<<8 | uint32(b[i*4+3]))
	}
	if _, ok := p.get("UUIDMost"); ok {
		join := func(a, b int32) int64 { return int64(uint64(uint32(a))<<32 | uint64(uint32(b))) }
		p.set("UUIDMost", tag{tagLong, join(v[0], v[1])})
		p.set("UUIDLeast", tag{tagLong, join(v[2], v[3])})
		return nil
	}
	p.set("UUID", tag{tagInts, v[:]})
	return nil
}

// GiveOwnerTo guarda los datos del dueño en la copia dst con el id que tendra en
// el servidor: inventario, cofre de ender, posicion, logros y estadisticas.
func (w *World) GiveOwnerTo(dst, id string) error {
	if !w.HasOwner {
		return nil
	}
	if !uuidRE.MatchString(id) {
		return fmt.Errorf(idioma.T("identificador de jugador no válido: %q"), id)
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	l := w.layout()

	player := append(compound{}, w.owner...)
	if err := setPlayerID(&player, id); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := writeNBT(&b, player); err != nil {
		return err
	}
	if err := writeFile(root, path.Join(l.data, id+".dat"), b.Bytes()); err != nil {
		return err
	}
	if w.id == "" || w.id == id {
		return nil
	}
	for _, dir := range []string{l.advancements, l.stats} {
		content, err := fs.ReadFile(w.fsys, path.Join(dir, w.id+".json"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			err = writeFile(root, path.Join(dir, id+".json"), content)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func writeFile(root *os.Root, name string, b []byte) error {
	name = filepath.FromSlash(name)
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return root.WriteFile(name, b, 0o644)
}
