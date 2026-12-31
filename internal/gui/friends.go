package gui

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// friendsCard explica que mods necesitan los amigos y los junta en un archivo. nil si no
// necesitan nada.
func (p *serverPage) friendsCard() fyne.CanvasObject {
	f, ok := p.srv.FriendMods()
	if !ok {
		mods := slices.ContainsFunc(p.srv.Addons(), func(a core.Addon) bool { return a.Dir == "mods" && a.On })
		if !mods {
			return nil
		}
		return card(hint(idioma.T("Tus amigos no tienen que instalar nada: según Modrinth, ninguno de estos mods es obligatorio para ellos.")))
	}
	buttons := hbox(8)
	if f.Pack != nil {
		buttons.Add(button(idioma.T("Copiar enlace del modpack"), theme.ContentCopyIcon(), func() {
			p.u.fy.Clipboard().SetContent("https://modrinth.com/project/" + f.Pack.ID)
			p.u.toast(idioma.T("Enlace copiado. Pégaselo a tus amigos."), false)
		}))
	}
	if len(f.Mods) > 0 {
		buttons.Add(primary(idioma.T("Crear archivo con los mods"), theme.DownloadIcon(), p.exportMods))
	}
	return card(vbox(10, newLine(idioma.T("Lo que necesitan tus amigos"), 16, colText, true), flush(para(show(f.Text()))), hint(idioma.T(core.FriendsMissing)), container.NewHBox(buttons)))
}

func (p *serverPage) exportMods() {
	p.u.toast(idioma.T("Juntando los mods…"), false)
	p.u.async(func() {
		dir, err := p.srv.ExportFriendMods()
		fyne.Do(func() {
			if err != nil {
				p.u.fail(err)
				return
			}
			var m *modal
			m = p.u.modal(idioma.T("Mods para tus amigos"), 540, vbox(12,
				flush(para(idioma.T("Hay dos archivos con los mismos mods. Pásales el que les sirva, por WhatsApp, una USB o como prefieras:"))),
				setting(idioma.T("El .mrpack, lo más fácil"), idioma.T("Se importa en Prism Launcher o Modrinth App e instala todo"), vbox(0)),
				setting(idioma.T("El .zip, para cualquier launcher"), idioma.T("Trae los mods y un LEEME con los pasos"), vbox(0)),
				hint(idioma.T("Si cambias los mods del servidor, crea los archivos otra vez y pásalos de nuevo."))),
				button(idioma.T("Cerrar"), nil, func() { m.close() }),
				primary(idioma.T("Abrir la carpeta"), theme.FolderOpenIcon(), func() { p.u.openDir(dir) }))
		})
	})
}

func (u *ui) openDir(dir string) {
	path := filepath.ToSlash(dir)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // C:/…
	}
	if err := u.fy.OpenURL(&url.URL{Scheme: "file", Path: path}); err != nil {
		u.fail(err)
	}
}
