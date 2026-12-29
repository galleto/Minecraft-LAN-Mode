package core

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// isolate evita que Java abra una ventana de consola.
func isolate(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
