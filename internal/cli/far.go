package cli

import (
	"fmt"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/galleto/CraftEnCasa/internal/core"
	"github.com/galleto/CraftEnCasa/internal/firewall"
)

type farMsg struct{ err error }

func farState(u *ui, v core.Snapshot) string {
	switch {
	case v.FarBusy:
		return u.spin() + " " + core.FarBusy
	case v.FarAddress != "" && v.FarPersonal:
		return "entrada abierta: copia la invitación de cada amigo en Jugadores"
	case v.FarAddress != "":
		return u.th.Selected.Render(v.FarAddress) + fmt.Sprintf("  puerto %d", v.FarPort)
	}
	return "entrada cerrada"
}

// farRows abre y cierra la entrada para los de fuera.
func (s *serverScreen) farRows(v core.Snapshot) []item {
	shut := func() tea.Cmd { return func() tea.Msg { s.srv.CloseFar(); return farMsg{} } }
	switch {
	case !v.Remote || v.State != core.Running:
		return nil
	case v.FarBusy:
		return []item{{key: "far", label: "Cancelar la entrada", enter: shut}}
	case v.FarPersonal && v.FarAddress != "":
		return append(s.phoneRow(v), item{key: "far", label: core.FarClose, enter: shut})
	case v.FarAddress != "":
		return append([]item{{key: "invite", label: "Copiar invitación", value: "para tus amigos de lejos", enter: func() tea.Cmd {
			return tea.Batch(tea.SetClipboard(core.FarInvite(v)), s.u.notify("Invitación enviada al portapapeles. "+core.FarSecret, false))
		}}}, append(s.phoneRow(v), item{key: "far", label: core.FarClose, enter: shut})...)
	}
	return []item{{key: "far", label: "Dejar entrar a los de lejos", value: "abre la entrada desde internet", enter: func() tea.Cmd {
		s.u.push(newDialog(s.u, core.FarTitle, core.FarAskText()+" "+core.FarList,
			item{label: core.FarOpen, enter: func() tea.Cmd { s.u.pop(); return s.openFar() }},
			item{label: "Volver", enter: func() tea.Cmd { s.u.pop(); return nil }}))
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
	return []item{{key: "phones", label: "Copiar invitación de Bedrock", value: "celular, tablet o Windows", enter: func() tea.Cmd {
		return tea.Batch(tea.SetClipboard(core.FarBedrockInvite(v)), s.u.notify("Invitación enviada al portapapeles. "+core.FarSecret, false))
	}}}
}
