//go:build !windows

package core

import (
	"os/exec"
	"syscall"
)

// isolate evita que Ctrl+C llegue a Java: la app lo apaga con "stop".
func isolate(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
