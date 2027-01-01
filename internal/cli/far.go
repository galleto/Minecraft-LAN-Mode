package cli

import (
	"fmt"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

type farMsg struct{ err error }

func farState(u *ui, v core.Snapshot) string {
	switch {
	case v.FarBusy:
		return u.spin() + " " + idioma.T(core.FarBusy)
	case v.FarAddress != "":
		return u.th.Selected.Render(v.FarAddress) + fmt.Sprintf(idioma.T("  puerto %d"), v.FarPort)
	}
	return idioma.T("entrada cerrada")
}

// farRows abre y cierra la entrada para los de fuera.
func (s *serverScreen) farRows(v core.Snapshot) []item {
	shut := func() tea.Cmd { return func() tea.Msg { s.srv.CloseFar(); return farMsg{} } }
	switch {
	case !v.Remote || v.State != core.Running && (v.State != core.Sleeping || v.FarAddress == ""):
		return nil
	case v.FarBusy:
		return []item{{key: "far", label: idioma.T("Cancelar la entrada"), enter: shut}}
	case v.FarAddress != "":
		stay := item{key: "stay", label: idioma.T(core.FarStay), value: core.FarUntilText(v)}
		if v.FarStay {
			stay.label = idioma.T(core.FarLimit)
		}
		stay.enter = func() tea.Cmd {
			if err := s.srv.SetFarStay(!v.FarStay); err != nil {
				return s.u.fail(err)
			}
			return nil
		}
		clock := []item{stay}
		if v.FarSoon {
			clock = append(clock, item{key: "more", label: idioma.T(core.FarMore), value: idioma.T("ya casi se cierra"), enter: func() tea.Cmd { s.srv.FarExtend(); return nil }})
		}
		return append([]item{{key: "invite", label: idioma.T("Copiar invitación"), value: idioma.T("para tus amigos de lejos"), enter: func() tea.Cmd {
			return tea.Batch(tea.SetClipboard(core.FarInvite(v)), s.u.notify(idioma.T("Invitación enviada al portapapeles. ")+idioma.T(core.FarSecret), false))
		}}}, append(append(s.phoneRow(v), clock...), item{key: "far", label: idioma.T(core.FarClose), enter: shut})...)
	}
	return []item{{key: "far", label: idioma.T("Dejar entrar a los de lejos"), value: idioma.T("abre la entrada desde internet"), enter: func() tea.Cmd {
		s.u.push(newDialog(s.u, idioma.T(core.FarTitle), core.FarAskText(v)+" "+idioma.T(core.FarList),
			item{label: idioma.T(core.FarOpen), enter: func() tea.Cmd { s.u.pop(); return s.openFar() }},
			item{label: idioma.T("Volver"), enter: func() tea.Cmd { s.u.pop(); return nil }}))
		return nil
	}}}
}

func (s *serverScreen) openFar() tea.Cmd {
	if runtime.GOOS == "windows" || !firewall.NeedsPermission() {
		return func() tea.Msg { return farMsg{s.srv.OpenFar(nil)} }
	}
	// La contraseña se pide antes, en esta misma terminal.
	return tea.ExecProcess(exec.Command("sudo", "-v"), func(err error) tea.Msg {
		if err != nil {
			return farMsg{firewall.ErrDenied}
		}
		return farMsg{s.srv.OpenFar([]string{"sudo", "-n"})}
	})
}

// phoneRow invita a los de Bedrock a un servidor de Java.
func (s *serverScreen) phoneRow(v core.Snapshot) []item {
	if v.Pure() || v.Bedrock == 0 {
		return nil
	}
	return []item{{key: "phones", label: idioma.T("Copiar invitación de Bedrock"), value: idioma.T("celular, tablet o Windows"), enter: func() tea.Cmd {
		return tea.Batch(tea.SetClipboard(core.FarBedrockInvite(v)), s.u.notify(idioma.T("Invitación enviada al portapapeles. ")+idioma.T(core.FarSecret), false))
	}}}
}
