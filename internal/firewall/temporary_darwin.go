package firewall

import (
	"context"
	"time"
)

// macOS filtra por programa, no por puerto, y pregunta el mismo la primera vez.
func openBriefly(context.Context, int, time.Duration, string, []string) (func(), error) {
	return func() {}, nil
}

func needsPermission() bool { return false }
