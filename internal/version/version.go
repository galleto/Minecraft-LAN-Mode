// Package version dice que version de la app es esta.
package version

// Version se cambia al compilar una Release: -ldflags "-X .../internal/version.Version=v1.0.0".
var Version = "desarrollo"

// Author es la firma que se ve en la app. El numero solo sale en las versiones publicadas.
func Author() string {
	if Version == "desarrollo" {
		return "by Galleto"
	}
	return "by Galleto  ·  " + Version
}

// Los enlaces salen como iconos al pie de la barra lateral.
const (
	GitHub  = "https://github.com/galleto"
	Discord = "https://discord.gg/qqa7ncseqw" // no caduca y lleva a la bienvenida
)
