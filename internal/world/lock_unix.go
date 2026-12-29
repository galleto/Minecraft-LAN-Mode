//go:build !windows

package world

import (
	"os"
	"syscall"
)

// locked consulta el bloqueo que Minecraft pone en session.lock, sin tocarlo.
func locked(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	l := syscall.Flock_t{Type: syscall.F_WRLCK}
	if err := syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &l); err != nil {
		return false
	}
	return l.Type != syscall.F_UNLCK
}
