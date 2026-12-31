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

// Link es un enlace del autor.
type Link struct{ Name, URL string }

// Discord es la invitacion permanente al servidor de ayuda. Vacia: no se muestra.
var Discord = ""

// AllLinks añade a Links la ayuda de Discord.
func AllLinks() []Link {
	if Discord == "" {
		return Links
	}
	return append([]Link{{"Discord", Discord}}, Links...)
}

// Links salen al pie de la barra lateral.
var Links = []Link{
	{"GitHub", "https://github.com/galleto"},
	{"Instagram", "https://www.instagram.com/nosoygael01/"},
}
