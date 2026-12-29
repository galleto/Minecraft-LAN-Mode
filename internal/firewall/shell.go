package firewall

import (
	"regexp"
	"strings"
)

var plainRE = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func quote(s string) string {
	if plainRE.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Shell es la orden para escribirla a mano en una terminal; vacia si no hay.
func Shell(t Target) string {
	argv, err := Command(t)
	if err != nil {
		return ""
	}
	out := []string{"sudo"}
	for _, a := range argv {
		out = append(out, quote(a))
	}
	return strings.Join(out, " ")
}
