// Una app de mentira para probar la actualizacion con un programa abierto de verdad.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/galleto/CraftEnCasa/internal/update"
	"github.com/galleto/CraftEnCasa/internal/version"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-version" {
		fmt.Println("CraftEnCasa", version.Version)
		return
	}
	// Argumento: archivo donde cada version que abre apunta la suya.
	f, err := os.OpenFile(os.Args[1], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	check(err)
	fmt.Fprintln(f, version.Version)
	f.Close()
	update.Clean()
	r, err := update.Check(context.Background())
	check(err)
	if r == nil {
		f, err := os.Create(os.Args[1] + ".fin")
		check(err)
		f.Close()
		return
	}
	check(r.Install(context.Background(), nil))
	check(update.Restart())
}

func check(err error) {
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
