//go:build !windows

package firewall

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Helper solo hace falta en Windows.
func Helper([]string) (code int, ok bool) { return 0, false }

func allow(ctx context.Context, t Target) error {
	argv, err := elevated(t)
	if err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
	if err == nil {
		return nil
	}
	if denied(err, string(out)) {
		return ErrDenied
	}
	if lines := strings.Fields(string(out)); len(lines) > 0 {
		return errors.New(idioma.T("no se pudo cambiar el firewall: ") + strings.Join(lines, " "))
	}
	return errors.New(idioma.T("no se pudo cambiar el firewall: ") + err.Error())
}
