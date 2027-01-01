//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

func hide(*exec.Cmd) {}

// detach la separa de la terminal: cerrarla no debe cerrar la app.
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
