package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
)

// Main abre los servidores de dir y muestra el menu de terminal.
func Main(dir string, o Options) error {
	app, warnings, err := core.Open(dir)
	if err != nil {
		return err
	}
	// SIGHUP llega al cerrar la ventana de la terminal: tambien hay que guardar.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	return Run(ctx, stop, app, warnings, o)
}
