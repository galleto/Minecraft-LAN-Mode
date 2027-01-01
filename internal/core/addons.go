package core

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/logline"
	"github.com/galleto/CraftEnCasa/internal/provider"
)

// installedAddon recuerda de donde salio un archivo, para poder actualizarlo.
type installedAddon struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	File        string `json:"file"`
	Version     string `json:"version"`
	Hash        string `json:"sha512"`
	ForEveryone bool   `json:"forEveryone,omitempty"`
	ServerOnly  bool   `json:"serverOnly,omitempty"`
}

// Addon es un plugin o mod que esta en la carpeta del servidor.
type Addon struct {
	Title, Version, File string
	Dir                  string // "plugins" o "mods"
	ID                   string // proyecto de Modrinth; vacio si se puso a mano
	On                   bool
	ForEveryone          bool // cada jugador tambien lo necesita
	ServerOnly           bool // no hace falta en el Minecraft de nadie
	Bedrock              bool // lo pone y lo actualiza la app para los de Bedrock
}

const (
	maxAddon     = 512 << 20
	AddonWarning = "Los hacen otras personas, no esta app. Instala solo los que conozcas o en los que confíes."
)

// AddonKinds son las clases que admite este servidor; vacio si ninguna.
func (s *Server) AddonKinds() []provider.AddonKind {
	return provider.AddonsFor(s.Snapshot().Provider)
}

var errNoKinds = idioma.Error("este tipo de servidor no usa plugins ni mods")

// Addons lee las carpetas en cada llamada: tambien salen los que el usuario puso a mano.
func (s *Server) Addons() []Addon {
	s.mu.Lock()
	known, bedrock := s.profile.Addons, s.profile.Bedrock
	s.mu.Unlock()
	var out []Addon
	for _, kind := range s.AddonKinds() {
		dir := filepath.Join(s.dir, kind.Dir)
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			file := strings.TrimSuffix(e.Name(), parked)
			if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(file), ".jar") {
				continue
			}
			a := Addon{File: file, Dir: kind.Dir, Title: logline.Clean(strings.ToValidUTF8(strings.TrimSuffix(file, filepath.Ext(file)), "?")), On: file == e.Name()}
			if i := slices.IndexFunc(known, func(k installedAddon) bool { return k.File == file }); i >= 0 {
				k := known[i]
				a.Title, a.Version, a.ID, a.ForEveryone, a.ServerOnly = k.Title, k.Version, k.ID, k.ForEveryone, k.ServerOnly
			} else if j, err := readJar(filepath.Join(dir, e.Name()), kind); err == nil && j.name != "" {
				a.Title, a.Version = j.name, j.version
			}
			a.Bedrock = bedrock && kind.Dir == s.bridgeDir() && (samePath(s.findPlugin("geyser", ""), file) || samePath(s.findPlugin("floodgate", ""), file))
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b Addon) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out
}

func samePath(path, file string) bool { return path != "" && filepath.Base(path) == file }

// Wanted es algo del catalogo que hay que instalar.
type Wanted struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Dir   string `json:"dir,omitempty"`

	// Solo modpacks.
	File   string `json:"file,omitempty"`   // archivo del usuario, en vez de Modrinth
	Curse  string `json:"curse,omitempty"`  // "proyecto/archivo" de CurseForge
	Page   string `json:"page,omitempty"`   // pagina para los amigos, si no es de Modrinth
	Loader string `json:"loader,omitempty"` // version de Forge que pide
}

// InstallAddon baja en segundo plano un complemento de Modrinth y lo que necesite.
func (s *Server) InstallAddon(w Wanted) error {
	return s.addonTask(idioma.T("Buscando ")+w.Title, func(ctx context.Context) (string, error) { return s.installAddon(ctx, w) })
}

func (s *Server) installAddon(ctx context.Context, w Wanted) (string, error) {
	have := map[string]bool{}
	for _, a := range s.Addons() {
		if a.ID != "" && a.On {
			have[a.ID] = true
		}
	}
	v := s.Snapshot()
	files, err := provider.ResolveAddon(ctx, v.Provider, v.Version, w.Dir, w.ID, have)
	if err != nil {
		return "", err
	}
	set, err := s.Settings()
	if err != nil {
		return "", err
	}
	if title := contentMods(files); title != "" && set.Bedrock && w.Dir == "mods" {
		return "", fmt.Errorf(idioma.T("%s lo tiene que instalar cada jugador, y en Bedrock no se puede: %w para celulares"), title, provider.ErrNoAddon)
	}
	if _, err := s.fetchNew(ctx, w.Dir, files, true); err != nil {
		return "", err
	}
	message := w.Title + idioma.T(" está instalado.")
	var extra []string
	everyone := false
	for _, f := range files {
		if f.Needed {
			extra = append(extra, f.Title)
		}
		everyone = everyone || f.ForEveryone
	}
	if len(extra) > 0 {
		message += idioma.T(" También se instaló lo que necesita: ") + strings.Join(extra, ", ") + "."
	}
	if everyone {
		message += idioma.T(" Tus amigos también tienen que instalarlo en su Minecraft.")
	}
	return message, nil
}

// installPending instala lo que se eligio al crear el servidor. Lo que falla por no tener
// version se quita de la lista, para que se pueda iniciar sin eso.
func (s *Server) installPending(ctx context.Context) error {
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	if p.Pack != nil {
		if err := s.installPack(ctx, *p.Pack); err != nil {
			return fmt.Errorf(idioma.T("no se pudo instalar el modpack %s: %w"), p.Pack.Title, err)
		}
		s.mu.Lock()
		p = s.profile
		s.mu.Unlock()
		from := *p.Pack
		from.File = "" // ya no hace falta, y es una ruta personal
		p.FromPack, p.Pack = &from, nil
		if err := s.saveProfile(p); err != nil {
			return err
		}
	}
	var missing []string
	for _, w := range p.Pending {
		s.say(idioma.T("Buscando ") + w.Title)
		_, err := s.installAddon(ctx, w)
		if err != nil && !errors.Is(err, provider.ErrNoAddon) {
			return err
		}
		if err != nil {
			missing = append(missing, w.Title)
		}
		s.mu.Lock()
		p := s.profile
		s.mu.Unlock()
		p.Pending = slices.DeleteFunc(slices.Clone(p.Pending), func(x Wanted) bool { return x.ID == w.ID })
		if err := s.saveProfile(p); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		return errors.New(idioma.T("no hay versión compatible de ") + strings.Join(missing, ", ") + idioma.T(". Pulsa Iniciar otra vez para seguir sin eso"))
	}
	return nil
}

// UpdateAddons pone al dia los que vinieron de Modrinth. Los que no tengan version se
// dejan como estan y se dice cuales son.
func (s *Server) UpdateAddons() error {
	return s.addonTask(idioma.T("Buscando versiones nuevas"), func(ctx context.Context) (string, error) {
		v := s.Snapshot()
		have := map[string]bool{}
		all := s.Addons()
		for _, a := range all {
			if a.ID != "" {
				have[a.ID] = true
			}
		}
		if len(have) == 0 {
			return "", errors.New(idioma.T("solo se pueden actualizar los que instalaste desde el buscador"))
		}
		var old []string
		updated := 0
		for _, a := range all {
			if a.ID == "" {
				continue
			}
			s.say(idioma.T("Revisando ") + a.Title)
			files, err := provider.ResolveAddon(ctx, v.Provider, v.Version, a.Dir, a.ID, have)
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if errors.Is(err, provider.ErrNoAddon) {
				old = append(old, a.Title)
				continue
			}
			if err != nil {
				return "", err
			}
			n, err := s.fetchNew(ctx, a.Dir, files, a.On)
			if err != nil {
				return "", err
			}
			updated += n
		}
		message := idioma.T("Ya tenías todo al día.")
		if updated > 0 {
			message = fmt.Sprintf(idioma.T("Listo: %d archivos actualizados."), updated)
			if updated == 1 {
				message = idioma.T("Listo: 1 archivo actualizado.")
			}
		}
		if len(old) > 0 {
			message += idioma.T(" No se encontró versión para la ") + v.Version + idioma.T(" de: ") + strings.Join(old, ", ") + "."
		}
		return message, nil
	})
}

func (s *Server) addonTask(message string, do func(context.Context) (string, error)) error {
	if len(s.AddonKinds()) == 0 {
		return errNoKinds
	}
	ctx, err := s.begin(message)
	if err != nil {
		return err
	}
	go func() { s.finish(do(ctx)) }()
	return nil
}

// fetchNew baja primero todo a una carpeta aparte: si algo falla, no queda nada a medias.
func (s *Server) fetchNew(ctx context.Context, where string, files []provider.AddonFile, on bool) (int, error) {
	kind, ok := provider.AddonKindIn(s.Snapshot().Provider, where)
	if !ok {
		return 0, errNoKinds
	}
	dir := filepath.Join(s.dir, kind.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	tmp, err := os.MkdirTemp(s.dir, ".descargas-*")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tmp)
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	p.Addons = slices.Clone(p.Addons)
	var todo []provider.AddonFile
	for _, f := range files {
		i := slices.IndexFunc(p.Addons, func(k installedAddon) bool { return k.ID == f.ID })
		if i >= 0 && p.Addons[i].Hash == f.Hash && s.addonPath(dir, p.Addons[i].File) != "" {
			if on {
				if err := s.switchFile(kind.Dir, p.Addons[i].File, true); err != nil {
					return 0, err
				}
			}
			continue
		}
		if err := download.Fetch(ctx, f.File, filepath.Join(tmp, f.Name), s.progress); err != nil {
			return 0, err
		}
		todo = append(todo, f)
	}
	for _, f := range todo {
		j, _ := readJar(filepath.Join(tmp, f.Name), kind)
		if err := s.placeAddon(&p, kind, filepath.Join(tmp, f.Name), f.Name, f.ID, j.id, on || f.Needed); err != nil {
			return 0, err
		}
		p.Addons = append(p.Addons, installedAddon{f.ID, logline.Clean(f.Title), f.Name, logline.Clean(f.Version), f.Hash, f.ForEveryone, f.ServerOnly})
		if err := s.saveProfile(p); err != nil {
			return 0, err
		}
	}
	return len(todo), nil
}

// addonPath es la ruta de un complemento, encendido o apagado; "" si no esta.
func (s *Server) addonPath(dir, file string) string {
	for _, p := range []string{filepath.Join(dir, file), filepath.Join(dir, file+parked)} {
		if st, err := os.Lstat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// placeAddon mueve el archivo a su sitio y quita la version anterior: dos copias del
// mismo impiden arrancar.
func (s *Server) placeAddon(p *profile, kind provider.AddonKind, from, name, project, internal string, on bool) error {
	dir := filepath.Join(s.dir, kind.Dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var gone []string
	for _, e := range entries {
		file := strings.TrimSuffix(e.Name(), parked)
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(file), ".jar") {
			continue
		}
		same := file == name || project != "" && slices.ContainsFunc(p.Addons, func(k installedAddon) bool { return k.ID == project && k.File == file })
		if !same && internal != "" {
			j, err := readJar(filepath.Join(dir, e.Name()), kind)
			same = err == nil && j.id == internal
		}
		if same {
			gone = append(gone, e.Name())
		}
	}
	to := filepath.Join(dir, name)
	if !on {
		to += parked
	}
	for _, g := range gone {
		if err := os.Remove(filepath.Join(dir, g)); err != nil {
			return err
		}
		file := strings.TrimSuffix(g, parked)
		p.Addons = slices.DeleteFunc(p.Addons, func(k installedAddon) bool { return k.File == file })
	}
	p.Addons = slices.DeleteFunc(p.Addons, func(k installedAddon) bool { return project != "" && k.ID == project })
	return os.Rename(from, to)
}

// AddFile copia un .jar del usuario al servidor. El original no se toca.
func (s *Server) AddFile(path string) (title string, err error) {
	kinds := s.AddonKinds()
	if len(kinds) == 0 {
		return "", errNoKinds
	}
	name := filepath.Base(path)
	if !provider.SafeJar(name) {
		return "", errors.New(idioma.T("elige un archivo .jar"))
	}
	kind, j := provider.AddonKind{}, jarInfo{}
	for _, k := range kinds {
		if j, err = readJar(path, k); err != nil {
			return "", err
		}
		if j.ok {
			kind = k
			break
		}
	}
	if !j.ok {
		return "", j.wrong(kinds)
	}
	if _, err := s.begin(idioma.T("Añadiendo ") + name); err != nil {
		return "", err
	}
	defer func() { s.finish("", nil) }()
	dir := filepath.Join(s.dir, kind.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(s.dir, ".descargas-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, in)
	if err := errors.Join(err, tmp.Chmod(0o644), tmp.Close()); err != nil {
		return "", err
	}
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	p.Addons = slices.Clone(p.Addons)
	if err := s.placeAddon(&p, kind, tmp.Name(), name, "", j.id, true); err != nil {
		return "", err
	}
	if title = j.name; title == "" {
		title = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return title, s.saveProfile(p)
}

// SwitchAddon apaga un complemento sin borrarlo, o lo vuelve a encender.
func (s *Server) SwitchAddon(a Addon, on bool) error {
	if _, err := s.editAddon(a); err != nil {
		return err
	}
	defer func() { s.finish("", nil) }()
	return s.switchFile(a.Dir, a.File, on)
}

// switchFile es SwitchAddon con el servidor ya reservado.
func (s *Server) switchFile(dir, file string, on bool) error {
	path := filepath.Join(s.dir, dir, file)
	from, to := path, path+parked
	if on {
		from, to = to, from
	}
	if _, err := os.Lstat(from); os.IsNotExist(err) {
		return nil // ya estaba asi
	}
	return os.Rename(from, to)
}

func (s *Server) editAddon(a Addon) (context.Context, error) {
	if a.Bedrock {
		return nil, errors.New(idioma.T("lo necesitan los de Bedrock: para quitarlo, desactiva su entrada en Ajustes"))
	}
	if _, ok := provider.AddonKindIn(s.Snapshot().Provider, a.Dir); !ok || !provider.SafeJar(a.File) {
		return nil, errors.New(idioma.T("archivo no válido"))
	}
	return s.begin(idioma.T("Cambiando ") + a.Title)
}

// RemoveAddonText explica que pasa al quitarlo.
func (s *Server) RemoveAddonText(a Addon) string {
	if a.Dir == "mods" && s.HasWorld() {
		return idioma.T("Los bloques y objetos que venían de ") + a.Title + idioma.T(" desaparecerán del mundo. Antes se guarda una copia del mundo.")
	}
	return idioma.T("Se borrará ") + a.Title + idioma.T(" de este servidor. Su configuración se conserva por si lo vuelves a instalar.")
}

// RemoveAddon lo borra en segundo plano. Con mods, copia antes el mundo.
func (s *Server) RemoveAddon(a Addon) error {
	ctx, err := s.editAddon(a)
	if err != nil {
		return err
	}
	go func() { s.finish(s.removeAddon(ctx, a)) }()
	return nil
}

func (s *Server) removeAddon(ctx context.Context, a Addon) (string, error) {
	message := a.Title + idioma.T(" ya no está en el servidor.")
	if a.Dir == "mods" && s.HasWorld() {
		s.say(idioma.T("Copiando el mundo"))
		path, err := s.backupWorld(ctx, idioma.T("antes de quitar un mod"))
		if err != nil {
			return "", fmt.Errorf(idioma.T("no se quitó porque falló la copia del mundo: %w"), err)
		}
		message += idioma.T(" Copia del mundo: ") + path
	}
	path := s.addonPath(filepath.Join(s.dir, a.Dir), a.File)
	if path == "" {
		return "", errors.New(idioma.T("ese archivo ya no está"))
	}
	if err := os.Remove(path); err != nil {
		return "", err
	}
	s.mu.Lock()
	p := s.profile
	s.mu.Unlock()
	p.Addons = slices.DeleteFunc(slices.Clone(p.Addons), func(k installedAddon) bool { return k.File == a.File })
	return message, s.saveProfile(p)
}

// Count escribe un numero grande de forma corta.
func Count(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%d M", n/1_000_000)
	case n >= 1000:
		return fmt.Sprintf(idioma.T("%d mil"), n/1000)
	}
	return fmt.Sprint(n)
}

// jarInfo es lo que un .jar dice de si mismo.
type jarInfo struct {
	ok                bool // es de la clase que se buscaba
	id, name, version string
	forWhat           string // para que es, si no sirve aqui
}

// jarMarks dice para que es un .jar segun lo que lleva dentro.
var jarMarks = []struct{ file, what string }{
	{"plugin.yml", "un plugin, para servidores Paper o Purpur"}, {"paper-plugin.yml", "un plugin, para servidores Paper o Purpur"},
	{"META-INF/neoforge.mods.toml", "un mod de NeoForge"}, {"META-INF/mods.toml", "un mod de Forge"}, {"mcmod.info", "un mod de Forge"},
	{"fabric.mod.json", "un mod de Fabric"}, {"quilt.mod.json", "un mod de Quilt"},
	{"velocity-plugin.json", "un plugin de Velocity"}, {"bungee.yml", "un plugin de BungeeCord"},
}

func (j jarInfo) wrong(kinds []provider.AddonKind) error {
	if j.forWhat != "" {
		return fmt.Errorf(idioma.T("es %s, y este servidor usa otro tipo"), j.forWhat)
	}
	return fmt.Errorf(idioma.T("ese archivo no parece un %s de Minecraft"), kinds[0].Name)
}

var (
	pluginKey = regexp.MustCompile(`(?m)^(name|version):[ \t]*["']?([^"'#\r\n]+)`)
	tomlKey   = regexp.MustCompile(`(?m)^[ \t]*(modId|displayName|version)[ \t]*=[ \t]*["']([^"'\r\n]+)["']`)
	infoKey   = regexp.MustCompile(`"(modid|name|version)"[ \t]*:[ \t]*"([^"\r\n]+)"`)
)

// readJar mira que es un .jar. Algunos valen para varios tipos: interesa kind.
func readJar(path string, kind provider.AddonKind) (jarInfo, error) {
	st, err := os.Stat(path)
	if err != nil {
		return jarInfo{}, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxAddon {
		return jarInfo{}, errors.New(idioma.T("ese archivo no se puede usar"))
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return jarInfo{}, errors.New(idioma.T("el archivo .jar está dañado o incompleto"))
	}
	defer z.Close()
	inside := map[string]*zip.File{}
	for _, f := range z.File {
		inside[f.Name] = f
	}
	for _, mark := range kind.Marks {
		if f := inside[mark]; f != nil {
			j := jarInfo{ok: true}
			if r, err := f.Open(); err == nil {
				b, _ := io.ReadAll(io.LimitReader(r, 1<<20))
				r.Close()
				j.describe(mark, b)
			}
			return j, nil
		}
	}
	for _, m := range jarMarks {
		if inside[m.file] != nil {
			return jarInfo{forWhat: idioma.T(m.what)}, nil
		}
	}
	return jarInfo{}, nil
}

// describe saca el nombre y la version. Si no los entiende, se usa el nombre del archivo.
func (j *jarInfo) describe(mark string, b []byte) {
	clean := func(s string) string {
		if strings.Contains(s, "${") {
			return "" // plantilla sin rellenar
		}
		r := []rune(logline.Clean(strings.ToValidUTF8(strings.TrimSpace(s), "?")))
		return string(r[:min(len(r), 60)])
	}
	set := func(dst *string, v string) {
		if *dst == "" {
			*dst = clean(v)
		}
	}
	switch {
	case strings.HasSuffix(mark, ".yml"):
		for _, m := range pluginKey.FindAllStringSubmatch(string(b), -1) {
			if m[1] == "name" {
				set(&j.name, m[2])
				j.id = strings.ToLower(j.name)
			} else {
				set(&j.version, m[2])
			}
		}
	case mark == "quilt.mod.json":
		var m struct {
			Loader struct {
				ID, Version string
				Metadata    struct{ Name string }
			} `json:"quilt_loader"`
		}
		json.Unmarshal(b, &m)
		j.id, j.name, j.version = m.Loader.ID, clean(m.Loader.Metadata.Name), clean(m.Loader.Version)
	case mark == "fabric.mod.json":
		var m struct{ ID, Name, Version string }
		json.Unmarshal(b, &m) // algunos llevan saltos de linea sin escapar: basta con saber que es un mod
		j.id, j.name, j.version = m.ID, clean(m.Name), clean(m.Version)
	default:
		re := tomlKey
		if mark == "mcmod.info" {
			re = infoKey
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			switch m[1] {
			case "modId", "modid":
				set(&j.id, m[2])
			case "displayName", "name":
				set(&j.name, m[2])
			case "version":
				set(&j.version, m[2])
			}
		}
	}
}
