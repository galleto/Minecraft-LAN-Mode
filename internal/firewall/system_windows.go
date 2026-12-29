package firewall

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
)

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func check(ctx context.Context, t Target) Report {
	const name = "firewall de Windows"
	argv := powershell(checkScript(t))
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return Report{Unknown, name}
	}
	switch strings.TrimSpace(string(out)) {
	case "open":
		return Report{Open, name}
	case "blocked", "missing":
		return Report{Blocked, name}
	}
	return Report{Unknown, name}
}

// Command no se usa en Windows: el permiso se pide siempre con su propia ventana.
func Command(Target) ([]string, error) {
	return nil, errors.New("en Windows el permiso se pide en una ventana")
}

func elevated(t Target) ([]string, error) {
	if t.Java == "" {
		return nil, errors.New("inicia antes el servidor")
	}
	return powershell(elevateScript(t)), nil
}

func denied(err error, _ string) bool {
	var e *exec.ExitError
	return errors.As(err, &e) && e.ExitCode() == 126
}
