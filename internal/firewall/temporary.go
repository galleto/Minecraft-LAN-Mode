package firewall

import (
	"context"
	"time"
)

// OpenBriefly deja entrar desde internet a un puerto (TCP) de program, o de esta app si es "", durante limit como mucho.
// El permiso lo guarda un proceso aparte que lo quita solo si la app se cierra o falla.
// admin es como pedir permiso en una terminal, por ejemplo sudo; nil usa una ventana.
func OpenBriefly(ctx context.Context, port int, limit time.Duration, program string, admin []string) (func(), error) {
	return openBriefly(ctx, port, limit, program, admin)
}

// NeedsPermission dice si OpenBriefly pedira permiso de administrador.
func NeedsPermission() bool { return needsPermission() }
