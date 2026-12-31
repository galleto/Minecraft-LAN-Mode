package provider

import (
	"regexp"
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

// Latest devuelve la version estable mas reciente. Las que estan en pruebas para
// ese tipo de servidor solo cuentan si no hay otra.
func Latest(all []Version) string {
	for _, v := range all {
		if !v.Snapshot && !v.Beta {
			return v.ID
		}
	}
	for _, v := range all {
		if !v.Snapshot {
			return v.ID
		}
	}
	return ""
}

// Newest es la version estable del juego mas nueva, aunque este tipo de servidor aun
// la tenga en pruebas.
func Newest(all []Version) string {
	for _, v := range all {
		if !v.Snapshot {
			return v.ID
		}
	}
	return ""
}

// Find busca una version por su nombre exacto.
func Find(all []Version, id string) (Version, bool) {
	i := slices.IndexFunc(all, func(v Version) bool { return v.ID == id })
	if i < 0 {
		return Version{}, false
	}
	return all[i], true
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

var (
	preRE = regexp.MustCompile(`(?i) pre-?release (\d+)$`)
	rcRE  = regexp.MustCompile(`(?i) release candidate (\d+)$`)
)

// Match busca la version que un mundo dice tener. Los mundos guardan nombres como
// "1.21.9 Pre-Release 1", y la lista de Mojang, "1.21.9-pre1" o "26.4-pre-1".
func Match(all []Version, name string) string {
	for _, id := range []string{
		name,
		rcRE.ReplaceAllString(preRE.ReplaceAllString(name, "-pre$1"), "-rc$1"),
		rcRE.ReplaceAllString(preRE.ReplaceAllString(name, "-pre-$1"), "-rc-$1"),
	} {
		if id != "" && slices.ContainsFunc(all, func(v Version) bool { return v.ID == id }) {
			return id
		}
	}
	return ""
}

// ForWorld recomienda version para un mundo: la suya o, si no se ofrece, la ultima.
func ForWorld(all []Version, name string) string {
	if id := Match(all, name); id != "" {
		return id
	}
	return Latest(all)
}

// oldestDataVersion es el numero interno de la 1.18.1; hasta ahi se ofrecen todas.
const oldestDataVersion = 2865

// OlderThanWorld indica si id es anterior a la version del mundo. Si no se
// reconoce la del mundo, se avisa salvo que sea anterior a todas las ofrecidas.
func OlderThanWorld(all []Version, id, name string, dataVersion int) bool {
	if m := Match(all, name); m != "" {
		return IsDowngrade(all, m, id)
	}
	return dataVersion >= oldestDataVersion || dataVersion > 0 && IsOld(id)
}
