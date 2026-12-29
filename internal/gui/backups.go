package gui

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/firewall"
)

// backupsTab guarda, restaura y borra copias del mundo.
type backupsTab struct {
	p    *serverPage
	root fyne.CanvasObject
	now  *widget.Button
	help *line
	rows *fyne.Container
	list []core.Backup
	key  string
}

func newBackupsTab(p *serverPage) *backupsTab {
	t := &backupsTab{p: p, rows: vbox(6), help: newLine("", 12, colDim, false)}
	t.now = primary("Hacer una copia", theme.DocumentSaveIcon(), t.create)
	top := card(container.NewBorder(nil, nil, nil, centerV(t.now),
		centerV(vbox(2, newLine("Copias de seguridad del mundo", 16, colText, true), t.help))))
	t.root = container.NewBorder(top, nil, nil, nil, pad(container.NewVScroll(t.rows), 12, 0))
	return t
}

// load vuelve a leer las copias del disco.
func (t *backupsTab) load() {
	t.p.u.async(func() {
		list, err := t.p.srv.Backups()
		fyne.Do(func() {
			if err != nil {
				t.p.u.fail(err)
				return
			}
			t.list, t.key = list, ""
			t.refresh(t.p.srv.Snapshot())
		})
	})
}

func (t *backupsTab) refresh(v core.Snapshot) {
	ready := (v.State == core.Stopped || v.State == core.Running) && !v.Saving
	help := "Se guardan en este equipo y no se borran solas"
	switch {
	case v.Saving || v.State == core.Working && v.Total > 0:
		help = "Copiando el mundo…"
		if v.Total > 0 {
			help = fmt.Sprintf("Copiando el mundo… %d %%", v.Done*100/v.Total)
		}
	case v.State == core.Running:
		help = "Puedes hacerla sin parar el juego"
	}
	t.help.set(help, colDim)
	if ready != !t.now.Disabled() {
		if ready {
			t.now.Enable()
		} else {
			t.now.Disable()
		}
	}
	stopped := v.State == core.Stopped
	key := fmt.Sprint(stopped, len(t.list))
	if key == t.key {
		return
	}
	t.key = key
	t.rows.Objects = nil
	if len(t.list) == 0 {
		t.rows.Add(card(hint("Todavía no hay copias. La app también hace una sola antes de cambiar de versión o de tipo.")))
	}
	if !stopped && len(t.list) > 0 {
		t.rows.Add(notice("Detén el servidor para restaurar una copia.", colSky))
	}
	for _, b := range t.list {
		when, what := b.Label()
		restore := button("Restaurar", theme.HistoryIcon(), func() { t.restore(b) })
		if !stopped || b.Bad {
			restore.Disable()
		}
		remove := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() { t.remove(b) })
		t.rows.Add(card(container.NewBorder(nil, nil, nil, centerV(hbox(8, restore, remove)),
			centerV(vbox(2, newLine(when, 14, colText, true), newLine(capital(show(what))+"  ·  "+core.Size(b.Size), 12, colDim, false))))))
	}
	t.rows.Refresh()
}

func (t *backupsTab) create() {
	u := t.p.u
	t.now.Disable()
	u.async(func() {
		_, err := t.p.srv.Backup()
		fyne.Do(func() {
			if err != nil {
				u.fail(err)
			} else {
				u.toast("Copia del mundo guardada", false)
			}
			t.load()
		})
	})
}

func (t *backupsTab) restore(b core.Backup) {
	t.p.u.ask("Restaurar esta copia", t.p.srv.RestoreText(b), "Restaurar", false, func() {
		if err := t.p.srv.Restore(b); err != nil {
			t.p.u.fail(err)
			return
		}
		t.p.open(0) // ahi se ve el progreso y el resultado
	})
}

func (t *backupsTab) remove(b core.Backup) {
	when, _ := b.Label()
	t.p.u.ask("Borrar copia", "Vas a borrar la copia del "+when+". No se puede deshacer. El mundo actual no se toca.", "Borrar la copia", true, func() {
		if err := t.p.srv.DeleteBackup(b); err != nil {
			t.p.u.fail(err)
		}
		t.load()
	})
}

// checkWall mira el firewall al ponerse en linea y ofrece arreglarlo en el panel.
func (p *serverPage) checkWall() {
	if p.last != core.Running {
		p.panel.showWall(firewall.Report{State: firewall.Open})
		return
	}
	p.u.async(func() {
		r := p.srv.CheckFirewall()
		fyne.Do(func() {
			if p.last == core.Running {
				p.panel.showWall(r)
			}
		})
	})
}

func (t *panelTab) showWall(r firewall.Report) {
	text := core.FirewallText(r)
	t.wall.Objects = nil
	if text != "" {
		t.wall.Add(notice(text, colGold, container.NewHBox(button("Dejar entrar a mis amigos", nil, t.p.allowWall))))
	}
	visible(t.wall, text != "")
	t.root.Refresh()
}

func (p *serverPage) allowWall() {
	u := p.u
	u.ask("Dejar entrar a tus amigos", core.FirewallAsk, "Dar permiso", false, func() {
		m := u.modal("Esperando el permiso", 420, vbox(12, flush(para("Acepta el aviso del sistema para continuar.")), slim(widget.NewProgressBarInfinite())))
		m.canClose = false
		u.async(func() {
			err := p.srv.AllowFirewall()
			fyne.Do(func() {
				m.close()
				if err != nil {
					u.fail(err)
					return
				}
				u.toast("Listo: tus amigos ya pueden entrar", false)
				p.checkWall()
			})
		})
	})
}
