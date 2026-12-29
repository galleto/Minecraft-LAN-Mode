// lanmode-cli es la version de terminal: no necesita librerias graficas.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/galleto/Minecraft-LAN-Mode/internal/cli"
	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
)

func main() {
	def, err := core.DefaultDataDir()
	if err != nil {
		fail(err)
	}
	dir := flag.String("data", def, "carpeta de los servidores")
	flag.Bool("cli", true, "modo terminal (este programa siempre lo usa)")
	ascii := flag.Bool("ascii", false, "sin iconos ni acentos, para terminales antiguas")
	noColor := flag.Bool("no-color", false, "sin colores")
	flag.Parse()

	app, warnings, err := core.Open(*dir)
	if err != nil {
		fail(err)
	}
	// SIGHUP llega al cerrar la ventana de la terminal: tambien hay que guardar.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := cli.Run(ctx, stop, app, warnings, cli.Options{ASCII: *ascii, NoColor: *noColor}); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}
