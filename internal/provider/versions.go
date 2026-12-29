package provider

import (
	"slices"
	"strings"
)

// Family agrupa versiones: "1.21.9" es "1.21" y "26.4.1" es "26.x".
func Family(id string) string {
	parts := strings.SplitN(id, ".", 3)
	if parts[0] == "1" && len(parts) > 1 {
		return "1." + parts[1]
	}
	return parts[0] + ".x"
}

// Families devuelve las familias de las versiones estables, de nueva a antigua.
func Families(all []Version) []string {
	var out []string
	for _, v := range all {
		if f := Family(v.ID); !v.Snapshot && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// Latest devuelve la version estable mas reciente.
func Latest(all []Version) string {
	for _, v := range all {
		if !v.Snapshot {
			return v.ID
		}
	}
	return ""
}

// IsDowngrade indica si pasar de from a to es bajar de version. all va de nueva a
// antigua. Si from no aparece no se puede saber, y se avisa por precaucion.
func IsDowngrade(all []Version, from, to string) bool {
	at := func(id string) int {
		return slices.IndexFunc(all, func(v Version) bool { return v.ID == id })
	}
	f := at(from)
	return f < 0 || at(to) > f
}
