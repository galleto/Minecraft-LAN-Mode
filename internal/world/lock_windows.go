package world

import (
	"errors"
	"os"
	"syscall"
)

const errLockViolation = syscall.Errno(33)

// locked: en Windows, leer un archivo bloqueado por otro programa da error.
func locked(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return errors.Is(err, syscall.Errno(32)) // en uso por otro programa
	}
	defer f.Close()
	_, err = f.Read(make([]byte, 1))
	return errors.Is(err, errLockViolation)
}
