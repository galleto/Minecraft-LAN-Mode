package provider

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Muchos modpacks solo estan en CurseForge. Su API pide una clave que CurseForge da a cada
// proyecto: no esta en el codigo, se pone al compilar las versiones publicadas. Sin clave la
// app funciona igual, con Modrinth y con archivos.

// curseKey se cambia al compilar: -ldflags "-X .../internal/provider.curseKey=…".
var curseKey = ""

var curseURL = "https://api.curseforge.com/v1"

const (
	curseGame  = "432"  // Minecraft
	cursePacks = "4471" // modpacks
)

func init() {
	curseKey = strings.TrimSpace(cmp.Or(os.Getenv("CRAFTENCASA_CURSEFORGE_KEY"), curseKey))
	download.SetSiteKey(curseKey)
}

// Curse indica si se puede buscar en CurseForge.
func Curse() bool { return curseKey != "" }

type curseMod struct {
	ID        int
	Name      string
	Slug      string
	Summary   string
	Downloads float64 `json:"downloadCount"`
	Authors   []struct{ Name string }
	Links     struct {
		Web string `json:"websiteUrl"`
	}
	Share *bool `json:"allowModDistribution"`
}

type curseFile struct {
	ID       int
	Name     string `json:"displayName"`
	FileName string
	Type     int    `json:"releaseType"` // 1 terminada, 2 beta, 3 alpha
	URL      string `json:"downloadUrl"` // vacia si el autor no deja que la bajen otras apps
	Hashes   []struct {
		Value string
		Algo  int
	}
	Games  []string `json:"gameVersions"` // tambien trae "Forge", "Fabric"…
	Server int      `json:"serverPackFileId"`
}

// BlockedError: el autor no deja que otras apps bajen su modpack.
type BlockedError struct{ Title, Page string }

func (e *BlockedError) Error() string {
	return fmt.Sprintf(idioma.T("el autor de %s no deja que otras apps lo descarguen: hay que bajarlo de su página"), e.Title)
}

// SearchCurse busca modpacks en CurseForge.
func SearchCurse(ctx context.Context, text string) ([]Addon, error) {
	v := url.Values{"gameId": {curseGame}, "classId": {cursePacks}, "sortField": {"2"}, "sortOrder": {"desc"}, "pageSize": {"20"}}
	if text != "" {
		v.Set("searchFilter", text)
	}
	var r struct{ Data []curseMod }
	if err := download.JSON(ctx, curseURL+"/mods/search?"+v.Encode(), &r); err != nil {
		return nil, err
	}
	var out []Addon
	for _, m := range r.Data {
		a := Addon{ID: strconv.Itoa(m.ID), Slug: m.Slug, Title: m.Name, About: m.Summary, Downloads: int(m.Downloads), Curse: true, Page: cursePage(m)}
		if len(m.Authors) > 0 {
			a.Author = m.Authors[0].Name
		}
		out = append(out, a)
	}
	return out, nil
}

func cursePage(m curseMod) string {
	if u, err := url.Parse(m.Links.Web); err == nil && u.Scheme == "https" && u.Host == "www.curseforge.com" {
		return u.String()
	}
	return "https://www.curseforge.com/minecraft/modpacks/" + url.PathEscape(m.Slug)
}

// ResolveCurse elige el Server Pack mas reciente que esta app sabe instalar.
func ResolveCurse(ctx context.Context, id string) (Pack, error) {
	if _, err := strconv.Atoi(id); err != nil {
		return Pack{}, errors.New(idioma.T("modpack no válido"))
	}
	base := curseURL + "/mods/" + id
	var m struct{ Data curseMod }
	if err := download.JSON(ctx, base, &m); err != nil {
		return Pack{}, err
	}
	page := cursePage(m.Data)
	if m.Data.Share != nil && !*m.Data.Share {
		return Pack{}, &BlockedError{m.Data.Name, page}
	}
	var all struct{ Data []curseFile }
	if err := download.JSON(ctx, base+"/files?pageSize=50", &all); err != nil {
		return Pack{}, err
	}
	slices.SortStableFunc(all.Data, func(a, b curseFile) int { return cmp.Or(cmp.Compare(max(a.Type, 1), max(b.Type, 1)), b.ID-a.ID) })
	offers := map[string][]Version{}
	old := false
	for _, f := range all.Data {
		if f.Server == 0 {
			continue
		}
		kind, game, err := f.target(ctx, offers)
		if err != nil {
			return Pack{}, err
		}
		if game == "" {
			old = true
			continue
		}
		p, err := curseServer(ctx, id, strconv.Itoa(f.Server))
		if err != nil {
			return Pack{}, err
		}
		if p.URL == "" {
			return Pack{}, &BlockedError{m.Data.Name, page}
		}
		p.Title, p.Label, p.Version, p.Page, p.ServerType, p.Game = m.Data.Name, m.Data.Name, strings.TrimSpace(strings.TrimPrefix(f.Name, m.Data.Name)), page, kind, game
		return peekServer(ctx, p, offers)
	}
	if old {
		return Pack{}, errors.New(m.Data.Name + idioma.T(" no tiene una versión que esta app pueda instalar"))
	}
	return Pack{}, errors.New(m.Data.Name + idioma.T(" no publica archivos para servidor en CurseForge"))
}

// target dice para que servidor es un archivo; game vacio si esta app no lo instala.
func (f curseFile) target(ctx context.Context, offers map[string][]Version) (kind, game string, err error) {
	kinds := []string{}
	for _, t := range []string{"neoforge", "forge", "fabric", "quilt"} {
		if slices.ContainsFunc(f.Games, func(g string) bool { return strings.EqualFold(g, t) }) {
			kinds = append(kinds, t)
		}
	}
	if len(kinds) == 0 {
		kinds = []string{"forge"} // los antiguos no lo dicen
	}
	for _, t := range kinds {
		if offers[t] == nil {
			p, err := Get(t)
			if err != nil {
				return "", "", err
			}
			if offers[t], err = p.Versions(ctx, false); err != nil {
				return "", "", err
			}
		}
		for _, g := range f.Games {
			if _, ok := Find(offers[t], g); ok {
				return t, g, nil
			}
		}
	}
	return "", "", nil
}

// peekServer mira dentro del Server Pack, que sabe mejor para que version es.
func peekServer(ctx context.Context, p Pack, offers map[string][]Version) (Pack, error) {
	z, err := download.OpenZip(ctx, p.URL)
	if err != nil {
		return p, nil // se comprueba al instalarlo
	}
	x, err := readPack(z)
	if errors.Is(err, errNotPack) || errors.Is(err, ErrClientPack) {
		return Pack{}, errors.New(p.Title + idioma.T(" no trae los mods dentro de sus archivos para servidor, y esta app no puede instalarlo"))
	}
	if err != nil {
		return p, nil
	}
	if x.ServerType == p.ServerType && x.Game == p.Game {
		p.Loader = x.Loader
	} else if _, ok := Find(offers[x.ServerType], x.Game); ok {
		p.ServerType, p.Game, p.Loader = x.ServerType, x.Game, x.Loader
	}
	return p, nil
}

func curseServer(ctx context.Context, id, file string) (Pack, error) {
	var r struct{ Data curseFile }
	if err := download.JSON(ctx, curseURL+"/mods/"+id+"/files/"+file, &r); err != nil {
		return Pack{}, err
	}
	f := r.Data
	p := Pack{Curse: id + "/" + file}
	if f.URL == "" {
		return p, nil
	}
	u, err := url.Parse(f.URL)
	if err != nil || !curseLink(u) {
		return Pack{}, errors.New(idioma.T("la descarga no viene de CurseForge"))
	}
	p.URL = u.String()
	for _, h := range f.Hashes {
		if h.Algo == 1 {
			p.HashAlgo, p.Hash = "sha1", h.Value
		}
	}
	if p.Hash == "" {
		return Pack{}, errors.New(idioma.T("CurseForge no indicó cómo verificar la descarga"))
	}
	return p, nil
}

// curseLink se cambia en las pruebas.
var curseLink = func(u *url.URL) bool {
	return u.Scheme == "https" && strings.HasSuffix(strings.ToLower(u.Hostname()), ".forgecdn.net")
}

// CurseDownload vuelve a pedir el archivo elegido al crear: los enlaces pueden cambiar.
func CurseDownload(ctx context.Context, ref, title string) (download.File, error) {
	id, file, _ := strings.Cut(ref, "/")
	for _, x := range []string{id, file} {
		if _, err := strconv.Atoi(x); err != nil {
			return download.File{}, errors.New(idioma.T("modpack no válido"))
		}
	}
	p, err := curseServer(ctx, id, file)
	if err == nil && p.URL == "" {
		err = &BlockedError{title, ""}
	}
	p.Label = title
	return p.File, err
}

// FindPacks busca en los dos catalogos. Si uno falla, se enseña el otro.
func FindPacks(ctx context.Context, q Query) ([]Addon, error) {
	if !Curse() || q.Topic != "" { // las categorias son las de Modrinth
		return SearchPacks(ctx, q)
	}
	type answer struct {
		list []Addon
		err  error
	}
	ch := make(chan answer, 1)
	go func() {
		list, err := SearchCurse(ctx, q.Text)
		ch <- answer{list, err}
	}()
	list, err := SearchPacks(ctx, q)
	other := <-ch
	if err != nil && other.err != nil {
		return nil, err
	}
	list = append(list, other.list...)
	sortFound(list, q.Text)
	return list, nil
}

// match puntua cuanto se parece un titulo a lo que se escribio. "Just Enough Items (JEI)"
// es JEI, y "Better MC [FORGE]" es Better MC.
func match(title, text string) int {
	plain := strings.NewReplacer(" ", "", "-", "", "'", "", "’", "", "_", "")
	q := plain.Replace(strings.ToLower(text))
	t := plain.Replace(strings.ToLower(title))
	for _, name := range strings.FieldsFunc(t, func(r rune) bool { return strings.ContainsRune("()[]", r) }) {
		if name == q {
			return 3
		}
	}
	switch {
	case t == q:
		return 3
	case strings.HasPrefix(t, q):
		return 2
	case strings.Contains(t, q):
		return 1
	}
	return 0
}

// Exact indica si lo que se escribio esta en la lista, y no solo algo parecido.
func Exact(list []Addon, text string) bool {
	return slices.ContainsFunc(list, func(a Addon) bool { return match(a.Title, text) == 3 })
}
