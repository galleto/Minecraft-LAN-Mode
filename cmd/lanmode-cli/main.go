// lanmode-cli es la version de terminal: no necesita librerias graficas.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/galleto/Minecraft-LAN-Mode/internal/cli"
	"github.com/galleto/Minecraft-LAN-Mode/internal/core"
	"github.com/galleto/Minecraft-LAN-Mode/internal/version"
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
	show := flag.Bool("version", false, "mostrar la versión")
	flag.Parse()
	if *show {
		fmt.Println("Minecraft LAN Mode", version.Version)
		return
	}
	if err := cli.Main(*dir, cli.Options{ASCII: *ascii, NoColor: *noColor}); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}
