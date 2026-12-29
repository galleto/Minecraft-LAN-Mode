package world

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const (
	oldID = "11111111-2222-4333-8444-555555555555"
	newID = "6b088707-39bd-3189-97a8-4ad1082e7124"
)

func player(id string) compound {
	p := compound{
		{"Pos", tag{tagList, list{tagDouble, []any{uint64(1), uint64(2), uint64(3)}}}},
		{"Inventory", tag{tagList, list{tagCompound, []any{compound{{"id", tag{tagString, "minecraft:diamond"}}}}}}},
		{"Raro", tag{tagLongs, []int64{-1, 1 << 62}}},
	}
	p.set("UUID", tag{tagInts, []int32{}})
	if err := setPlayerID(&p, id); err != nil {
		panic(err)
	}
	return p
}

func write(t *testing.T, path string, c compound) {
	t.Helper()
	var b bytes.Buffer
	if err := writeNBT(&b, c); err != nil {
		t.Fatal(err)
	}
	put(t, path, b.String())
}

func put(t *testing.T, path, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func level(data compound) compound { return compound{{"Data", tag{tagCompound, data}}} }

func version(name string, n int32) compound {
	return compound{{"LevelName", tag{tagString, "Mi mundo"}}, {"DataVersion", tag{tagInt, n}},
		{"Version", tag{tagCompound, compound{{"Name", tag{tagString, name}}}}}}
}

func oldWorld(t *testing.T) string {
	d := filepath.Join(t.TempDir(), "mundo viejo")
	data := append(version("1.21.9", 4554), field{"Player", tag{tagCompound, player(oldID)}}, field{"GameType", tag{tagInt, int32(1)}}, field{"Difficulty", tag{tagByte, int8(3)}})
	write(t, filepath.Join(d, "level.dat"), level(data))
	put(t, filepath.Join(d, "advancements", oldID+".json"), "logros")
	put(t, filepath.Join(d, "stats", oldID+".json"), "stats")
	put(t, filepath.Join(d, "region", "r.0.0.mca"), strings.Repeat("x", 5000))
	put(t, filepath.Join(d, "session.lock"), "☃")
	return d
}

func newWorld(t *testing.T) string {
	d := filepath.Join(t.TempDir(), "mundo nuevo")
	id := compound{}
	id.set("UUID", tag{tagInts, []int32{}})
	setPlayerID(&id, oldID)
	uuid, _ := id.get("UUID")
	write(t, filepath.Join(d, "level.dat"), level(append(version("26.4.1", 5141), field{"singleplayer_uuid", uuid})))
	write(t, filepath.Join(d, "players", "data", oldID+".dat"), player(oldID))
	put(t, filepath.Join(d, "players", "advancements", oldID+".json"), "logros")
	put(t, filepath.Join(d, "players", "stats", oldID+".json"), "stats")
	return d
}

func hashDir(t *testing.T, dir string) string {
	h := sha256.New()
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		i, _ := d.Info()
		h.Write([]byte(p + i.ModTime().String()))
		if !d.IsDir() {
			b, _ := os.ReadFile(p)
			h.Write(b)
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

func zipOf(t *testing.T, dir, prefix string) string {
	p := filepath.Join(t.TempDir(), "copia.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, _ error) error {
		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			b, _ := os.ReadFile(p)
			w, _ := z.Create(prefix + filepath.ToSlash(rel))
			w.Write(b)
		}
		return nil
	})
	z.Close()
	f.Close()
	return p
}

func TestImportKeepsOwner(t *testing.T) {
	old, recent := oldWorld(t), newWorld(t)
	for name, c := range map[string]struct {
		path string
		l    layout
	}{
		"carpeta hasta 1.21":     {old, oldLayout},
		"carpeta desde 26.1":     {recent, newLayout},
		"zip con carpeta":        {zipOf(t, old, "Mundo/"), oldLayout},
		"zip sin carpeta":        {zipOf(t, recent, ""), newLayout},
		"zip dentro de saves":    {zipOf(t, old, "saves/Mundo/"), oldLayout},
		"zip hecho en Windows":   {zipOf(t, old, `Mundo\`), oldLayout},
		"directo al level.dat":   {filepath.Join(old, "level.dat"), oldLayout},
		"ruta entre comillas":    {`"` + old + `"`, oldLayout},
		"ruta como al arrastrar": {strings.ReplaceAll(old, " ", `\ `), oldLayout},
	} {
		t.Run(name, func(t *testing.T) {
			if runtime.GOOS == "windows" && name == "ruta como al arrastrar" {
				t.Skip("solo en terminales de Linux y macOS")
			}
			before := hashDir(t, old) + hashDir(t, recent)
			w, err := Open(c.path)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if !w.HasOwner || w.Name != "Mi mundo" || w.Size == 0 {
				t.Fatalf("%+v", w.Info)
			}
			dst := filepath.Join(t.TempDir(), "world")
			if err := w.CopyTo(context.Background(), dst, nil); err != nil {
				t.Fatal(err)
			}
			if err := w.GiveOwnerTo(dst, newID); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(filepath.Join(dst, c.l.data, newID+".dat"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			got, err := readNBT(f)
			if err != nil || playerID(got) != newID {
				t.Fatalf("%v %v", playerID(got), err)
			}
			want := player(newID)
			for _, k := range []string{"Pos", "Inventory", "Raro"} {
				a, _ := got.get(k)
				b, _ := want.get(k)
				if !reflect.DeepEqual(a, b) {
					t.Errorf("%s cambió: %v", k, a)
				}
			}
			if v, _ := got.int("DataVersion"); c.l == oldLayout && v != 4554 {
				t.Errorf("DataVersion %d", v)
			}
			for dir, text := range map[string]string{c.l.advancements: "logros", c.l.stats: "stats"} {
				if b, _ := os.ReadFile(filepath.Join(dst, dir, newID+".json")); string(b) != text {
					t.Errorf("%s: %q", dir, b)
				}
			}
			if _, err := os.Stat(filepath.Join(dst, "session.lock")); err == nil {
				t.Error("copió session.lock")
			}
			if hashDir(t, old)+hashDir(t, recent) != before {
				t.Error("se modificó el original")
			}
		})
	}
}

func TestReadsWorldSettings(t *testing.T) {
	w, err := Open(oldWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	if w.Version != "1.21.9" || w.DataVersion != 4554 || w.Gamemode != "creative" || w.Difficulty != "hard" || len(w.Mods) != 0 {
		t.Errorf("%+v", w.Info)
	}
}

func TestDetectsMods(t *testing.T) {
	brands := func(b ...any) field { return field{"ServerBrands", tag{tagList, list{tagString, b}}} }
	modded := field{"WasModded", tag{tagByte, int8(1)}}
	for name, c := range map[string]struct {
		extra  []field
		mods   string
		server string
	}{
		"vanilla": {[]field{brands("vanilla")}, "", ""},
		"fabric":  {[]field{brands("vanilla", "fabric"), modded}, "fabric", ""},
		"paper":   {[]field{brands("Paper"), modded}, "", "Paper"},
		"otro":    {[]field{modded}, "Minecraft modificado", ""},
	} {
		d := t.TempDir()
		write(t, filepath.Join(d, "level.dat"), level(append(version("1.21.9", 4554), c.extra...)))
		w, err := Open(d)
		if err != nil {
			t.Fatal(name, err)
		}
		if strings.Join(w.Mods, ",") != c.mods || w.ServerType != c.server || w.HasOwner {
			t.Errorf("%s: %+v", name, w.Info)
		}
	}
}

func TestRejects(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "vacia", "x.txt"), "x")
	put(t, filepath.Join(d, "bedrock", "level.dat"), "\x0a\x00\x00\x00\x10\x00\x00\x00\x0a\x00\x00")
	os.MkdirAll(filepath.Join(d, "bedrock", "db"), 0o755)
	put(t, filepath.Join(d, "roto", "level.dat"), "\x1f\x8bno es gzip")
	put(t, filepath.Join(d, "bomba", "level.dat"), "\x0a\x00\x00\x0b\x00\x01a\x7f\xff\xff\xff")
	put(t, filepath.Join(d, "falso.zip"), "no soy un zip")
	put(t, filepath.Join(d, "foto.png"), "x")
	os.Rename(zipOf(t, filepath.Join(d, "vacia"), ""), filepath.Join(d, "sinmundo.zip"))
	two := t.TempDir()
	os.CopyFS(filepath.Join(two, "a"), os.DirFS(oldWorld(t)))
	os.CopyFS(filepath.Join(two, "b"), os.DirFS(oldWorld(t)))
	os.Rename(zipOf(t, two, ""), filepath.Join(d, "dos.zip"))
	for path, want := range map[string]string{
		"vacia": "falta level.dat", "bedrock": "Bedrock", "roto": "dañado", "bomba": "dañado", "falso.zip": "dañado",
		"foto.png": "carpeta del mundo o un .zip", "sinmundo.zip": "falta level.dat", "dos.zip": "varios mundos", "nada": "no se encuentra",
	} {
		if _, err := Open(filepath.Join(d, path)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := Open("relativa/mundo"); err == nil {
		t.Error("aceptó una ruta relativa")
	}
}

func TestCopySkipsLinksAndZipCannotEscape(t *testing.T) {
	d := oldWorld(t)
	secret := filepath.Join(t.TempDir(), "secreto")
	put(t, secret, "x")
	if err := os.Symlink(secret, filepath.Join(d, "enlace")); err != nil {
		t.Skip("sin enlaces en este sistema")
	}
	w, err := Open(d)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "world")
	if err := w.CopyTo(context.Background(), dst, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "enlace")); err == nil {
		t.Error("copió un enlace")
	}

	os.Remove(filepath.Join(d, "enlace"))
	z := zipOf(t, d, "")
	b, _ := os.ReadFile(z)
	// Mismo largo que "region/r.0.0.mca", para no alterar el .zip.
	os.WriteFile(z, bytes.ReplaceAll(b, []byte("region/r.0.0.mca"), []byte("../../../fuera.x")), 0o644)
	if w, err = Open(z); err != nil {
		return // rechazarlo tambien es correcto
	}
	defer w.Close()
	base := t.TempDir()
	w.CopyTo(context.Background(), filepath.Join(base, "a", "b", "world"), nil)
	os.MkdirAll(filepath.Join(base, "a", "b"), 0o755)
	w.CopyTo(context.Background(), filepath.Join(base, "a", "b", "world"), nil)
	for _, p := range []string{"fuera.x", "a/fuera.x", "a/b/fuera.x"} {
		if _, err := os.Stat(filepath.Join(base, p)); err == nil {
			t.Errorf("el .zip escribió en %s", p)
		}
	}
}

func TestCancelCopy(t *testing.T) {
	w, err := Open(oldWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.CopyTo(ctx, filepath.Join(t.TempDir(), "w"), nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestLegacyPlayerID(t *testing.T) {
	p := compound{{"UUIDMost", tag{tagLong, int64(0x1111111122224333)}}, {"UUIDLeast", tag{tagLong, int64(-0x7bbbaaaaaaaaaaab)}}}
	if playerID(p) != oldID {
		t.Error(playerID(p))
	}
	setPlayerID(&p, newID)
	if playerID(p) != newID || len(p) != 2 {
		t.Error(playerID(p))
	}
}

func TestPaperDimensions(t *testing.T) {
	src := t.TempDir()
	data := append(version("1.21.11", 4671), field{"ServerBrands", tag{tagList, list{tagString, []any{"Paper"}}}})
	write(t, filepath.Join(src, "casa", "level.dat"), level(data))
	alone, err := Open(filepath.Join(src, "casa"))
	if err != nil || !alone.NoDims {
		t.Fatalf("sin sus dimensiones: %+v %v", alone, err)
	}
	for _, d := range []string{"casa_nether", "casa_the_end"} {
		write(t, filepath.Join(src, d, "level.dat"), level(data))
	}
	put(t, filepath.Join(src, "casa_nether", "DIM-1", "region", "r.mca"), "nether")
	put(t, filepath.Join(src, "casa_the_end", "DIM1", "region", "r.mca"), "end")
	zipped := filepath.Join(src, "copia.zip")
	zipDir(t, src, zipped)
	for _, from := range []string{filepath.Join(src, "casa"), zipped} {
		w, err := Open(from)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(t.TempDir(), "world")
		if err := w.CopyTo(context.Background(), dst, nil); err != nil || w.NoDims {
			t.Fatalf("%v %+v", err, w.Info)
		}
		w.Close()
		for name, want := range map[string]string{"DIM-1": "nether", "DIM1": "end"} {
			if b, _ := os.ReadFile(filepath.Join(dst, name, "region", "r.mca")); string(b) != want {
				t.Errorf("%s: %s = %q", from, name, b)
			}
		}
	}
}

func zipDir(t *testing.T, dir, dst string) {
	t.Helper()
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	defer z.Close()
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if d.IsDir() || p == dst {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		b, _ := os.ReadFile(p)
		w, _ := z.Create(filepath.ToSlash(rel))
		w.Write(b)
		return nil
	})
}
