package core

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// En un servidor con mods cada jugador necesita los mismos. Aqui se juntan en un archivo.

const friendsDir = "para-amigos"

// FriendMods es lo que un amigo tiene que instalar para entrar.
type FriendMods struct {
	Loader string  // "Fabric", "NeoForge"…
	Game   string  // version de Minecraft
	Mods   []Addon // sin los que solo usa el servidor
	Pack   *Wanted // modpack del que salio el servidor
}

const FriendsMissing = "Si a alguien le falta un mod obligatorio, Minecraft no lo deja entrar."

// FriendMods devuelve false si los amigos no tienen que instalar nada: segun Modrinth,
// ninguno es obligatorio en su Minecraft. De los puestos a mano no se sabe.
func (s *Server) FriendMods() (FriendMods, bool) {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	if _, ok := provider.AddonKindIn(p.Provider, "mods"); !ok {
		return FriendMods{}, false
	}
	loader := p.Provider
	if loader == "arclight" {
		loader = "neoforge" // es lo que lleva dentro
	}
	prov, err := provider.Get(loader)
	if err != nil {
		return FriendMods{}, false
	}
	f := FriendMods{Loader: prov.Name(), Game: p.Version, Pack: p.FromPack}
	must := false
	for _, a := range s.Addons() {
		// Con un modpack, sus mods ya los trae el propio modpack.
		if a.Dir == "mods" && a.On && !a.ServerOnly && !a.Bedrock && (f.Pack == nil || a.ID != "") {
			f.Mods = append(f.Mods, a)
			must = must || a.ForEveryone || a.ID == ""
		}
	}
	if !must {
		f.Mods = nil
	}
	return f, len(f.Mods) > 0 || f.Pack != nil
}

// PackLink es la pagina del modpack; vacia si salio de un archivo.
func (f FriendMods) PackLink() string {
	if f.Pack == nil || f.Pack.ID == "" && f.Pack.Page == "" {
		return ""
	}
	return cmp.Or(f.Pack.Page, "https://modrinth.com/project/"+f.Pack.ID)
}

// Text explica que necesitan los amigos.
func (f FriendMods) Text() string {
	need := fmt.Sprintf(idioma.T("Necesitan Minecraft %s con %s"), f.Game, f.Loader)
	mods := fmt.Sprintf(idioma.T("estos %d mods"), len(f.Mods))
	if len(f.Mods) == 1 {
		mods = idioma.T("este mod")
	}
	switch {
	case f.Pack != nil && len(f.Mods) > 0:
		need = idioma.T("Necesitan el modpack ") + f.Pack.Title + idioma.T(", y además ") + mods
	case f.Pack != nil && f.Pack.ID == "":
		return idioma.T("Necesitan el modpack ") + f.Pack.Title + idioma.T(", en la misma versión. Se instala desde la app de CurseForge o Prism Launcher, buscándolo por su nombre: es el modpack normal, no el Server Pack.")
	case f.Pack != nil:
		return idioma.T("Necesitan el modpack ") + f.Pack.Title + idioma.T(". Se instala desde su launcher, buscándolo por ese nombre.")
	default:
		need += idioma.T(" y ") + mods
	}
	var names []string
	for i, a := range f.Mods {
		if i == 12 {
			names = append(names, fmt.Sprintf(idioma.T("y %d más"), len(f.Mods)-i))
			break
		}
		names = append(names, a.Title)
	}
	return need + ": " + strings.Join(names, ", ") + "."
}

// loaderVersion busca que version del cargador descargo el servidor.
func (s *Server) loaderVersion(serverType, game string) (key, version string) {
	dir := ""
	switch serverType {
	case "fabric":
		key, dir = "fabric-loader", "net/fabricmc/fabric-loader"
	case "quilt":
		key, dir = "quilt-loader", "org/quiltmc/quilt-loader"
	case "forge":
		key, dir = "forge", "net/minecraftforge/forge"
	case "neoforge", "arclight":
		key, dir = "neoforge", "net/neoforged/neoforge"
	}
	entries, _ := os.ReadDir(filepath.Join(s.dir, "libraries", filepath.FromSlash(dir)))
	newest := time.Time{}
	for _, e := range entries {
		if st, err := e.Info(); err == nil && e.IsDir() && st.ModTime().After(newest) {
			newest, version = st.ModTime(), e.Name()
		}
	}
	if version == "" && serverType == "forge" { // las antiguas lo dejan junto al servidor
		if found, _ := filepath.Glob(filepath.Join(s.dir, "forge-*.jar")); len(found) > 0 {
			version = strings.TrimSuffix(strings.TrimPrefix(filepath.Base(found[0]), "forge-"), ".jar")
			version = strings.TrimSuffix(version, "-universal")
		}
	}
	return key, strings.TrimPrefix(version, game+"-")
}

// ExportFriendMods crea los archivos para los amigos y devuelve la carpeta. El .mrpack lo
// importan launchers como Prism o Modrinth App, que instalan tambien el cargador.
func (s *Server) ExportFriendMods() (string, error) {
	f, ok := s.FriendMods()
	if !ok || len(f.Mods) == 0 {
		return "", errors.New(idioma.T("no hay mods que pasar a tus amigos"))
	}
	v := s.Snapshot()
	key, loader := s.loaderVersion(v.Provider, v.Version)
	if loader == "" {
		return "", errors.New(idioma.T("inicia el servidor una vez para que se descargue todo, y vuelve a intentarlo"))
	}
	dir := filepath.Join(s.dir, friendsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "mods-" + strings.Trim(slugRE.ReplaceAllString(strings.ToLower(v.Name), "-"), "-")
	index, err := json.MarshalIndent(map[string]any{"formatVersion": 1, "game": "minecraft", "versionId": time.Now().Format("2006-01-02 15:04"),
		"name": v.Name, "files": []any{}, "dependencies": map[string]string{"minecraft": v.Version, key: loader}}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := s.writeMods(filepath.Join(dir, name+".mrpack"), "overrides/mods/", "modrinth.index.json", index, f.Mods); err != nil {
		return "", err
	}
	return dir, s.writeMods(filepath.Join(dir, name+".zip"), "mods/", idioma.T("LEEME.txt"), []byte(f.readme(v.Name, loader)), f.Mods)
}

func (f FriendMods) readme(server, loader string) string {
	var b strings.Builder
	fmt.Fprintf(&b, idioma.T("Mods para entrar a %s\n\nNecesitas Minecraft Java %s con %s %s.\n\n"), server, f.Game, f.Loader, loader)
	if f.Pack != nil && f.Pack.ID == "" {
		fmt.Fprintf(&b, idioma.T("Primero instala el modpack %s desde CurseForge.\n\n"), strings.TrimSpace(f.Pack.Title+" "+f.Pack.Page))
	} else if f.Pack != nil {
		fmt.Fprintf(&b, idioma.T("Primero instala el modpack %s:\nhttps://modrinth.com/project/%s\n\n"), f.Pack.Title, f.Pack.ID)
	}
	b.WriteString(idioma.T("LO MAS FACIL\nSi tu launcher es Prism Launcher o Modrinth App, pide el archivo .mrpack e importalo: instala todo solo.\n\n"))
	fmt.Fprintf(&b, idioma.T("A MANO\n1. Instala %s %s para Minecraft %s y abrelo una vez.\n"), f.Loader, loader, f.Game)
	b.WriteString(idioma.T("2. Copia los archivos de la carpeta mods de este .zip a la carpeta mods de tu Minecraft:\n") +
		idioma.T("   Windows: pulsa Windows+R, escribe %appdata%\\.minecraft\\mods\n   Mac: ~/Library/Application Support/minecraft/mods\n   Linux: ~/.minecraft/mods\n") +
		idioma.T("   Si ya tenias mods de otro servidor o version, guardalos antes en otra carpeta.\n3. Abre Minecraft con ese perfil y entra al servidor.\n\nMODS\n"))
	for _, a := range f.Mods {
		fmt.Fprintf(&b, "- %s %s\n", a.Title, a.Version)
	}
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(b.String(), "\n", "\r\n")
	}
	return b.String()
}

// writeMods deja el archivo completo o nada.
func (s *Server) writeMods(dst, folder, note string, text []byte, mods []Addon) (err error) {
	out, err := os.CreateTemp(filepath.Dir(dst), ".mods-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // ya no esta si salio bien
	defer out.Close()
	z := zip.NewWriter(out)
	w, err := z.Create(note)
	if err == nil {
		_, err = w.Write(text)
	}
	for _, a := range mods {
		if err != nil {
			return err
		}
		err = func() error {
			in, err := os.Open(filepath.Join(s.dir, a.Dir, a.File))
			if err != nil {
				return err
			}
			defer in.Close()
			// Un .jar ya esta comprimido.
			w, err := z.CreateHeader(&zip.FileHeader{Name: path.Join(folder, a.File), Method: zip.Store})
			if err != nil {
				return err
			}
			_, err = io.Copy(w, in)
			return err
		}()
	}
	if err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chmod(out.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(out.Name(), dst)
}

// contentMods es el titulo del primer mod que cada jugador necesita, o "".
func contentMods(files []provider.AddonFile) string {
	i := slices.IndexFunc(files, func(f provider.AddonFile) bool { return f.ForEveryone })
	if i < 0 {
		return ""
	}
	return files[i].Title
}
