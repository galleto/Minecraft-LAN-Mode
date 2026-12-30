// lanmode es la app de escritorio. Con --cli usa la terminal (en Linux y macOS).
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/galleto/Minecraft-LAN-Mode/internal/cli"
	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/firewall"
	"github.com/galleto/Minecraft-LAN-Mode/internal/gui"
	"github.com/galleto/Minecraft-LAN-Mode/internal/version"
)

func main() {
	// En Windows, la app se vuelve a abrir con permiso solo para tocar el firewall.
	if code, ok := firewall.Helper(os.Args[1:]); ok {
		os.Exit(code)
	}
	def, err := core.DefaultDataDir()
	if err != nil {
		fail(err)
	}
	dir := flag.String("data", def, "carpeta de los servidores")
	text := flag.Bool("cli", false, "usar la terminal en vez de la ventana")
	ascii := flag.Bool("ascii", false, "terminal sin iconos ni acentos")
	noColor := flag.Bool("no-color", false, "terminal sin colores")
	show := flag.Bool("version", false, "mostrar la versión")
	flag.Parse()
	if *show {
		fmt.Println("Minecraft LAN Mode", version.Version)
		return
	}

	if *text {
		err = cli.Main(*dir, cli.Options{ASCII: *ascii, NoColor: *noColor})
	} else {
		var app *core.App
		var warnings []error
		if app, warnings, err = core.Open(*dir); err == nil {
			err = gui.Run(app, warnings)
		}
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}
