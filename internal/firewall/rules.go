package firewall

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// Lectura de las reglas de ufw y firewalld. No depende del sistema para poder probarla.

// ufwState decide segun user.rules: manda la primera regla que coincide.
func ufwState(rules, defaults string, t Target) State {
	subnet, err := netip.ParsePrefix(t.Subnet)
	if err != nil {
		return Unknown
	}
	for _, l := range strings.Split(rules, "\n") {
		// ### tuple ### allow tcp 25565 0.0.0.0/0 any 192.168.1.0/24 in
		f := strings.Fields(strings.TrimPrefix(l, "### tuple ###"))
		if !strings.HasPrefix(l, "### tuple ###") || len(f) < 6 {
			continue
		}
		action, _, _ := strings.Cut(f[0], "_")
		if action == "route:allow" || strings.HasPrefix(f[0], "route") {
			continue
		}
		dir := ""
		for _, x := range f[6:] {
			if x == "in" || x == "out" || strings.HasPrefix(x, "in_") || strings.HasPrefix(x, "out_") {
				dir = x
			}
		}
		if strings.HasPrefix(dir, "out") || strings.HasPrefix(dir, "in_") && dir != "in_"+t.Iface {
			continue
		}
		if f[1] != "tcp" && f[1] != "any" || !portIn(f[2], t.Port) || f[4] != "any" || !anyAddr(f[3]) || !covers(f[5], subnet) {
			continue
		}
		if action == "allow" || action == "limit" {
			return Open
		}
		return Blocked
	}
	for _, l := range strings.Split(defaults, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "DEFAULT_INPUT_POLICY="); ok {
			if strings.Trim(v, `"'`) == "ACCEPT" {
				return Open
			}
			return Blocked
		}
	}
	return Unknown
}

func anyAddr(s string) bool { return s == "0.0.0.0/0" || s == "any" }

func covers(rule string, subnet netip.Prefix) bool {
	if anyAddr(rule) {
		return true
	}
	p, err := netip.ParsePrefix(rule)
	return err == nil && p.Bits() <= subnet.Bits() && p.Contains(subnet.Addr())
}

// portIn entiende "any", "25565", "80,443" y rangos con ":" o "-".
func portIn(list string, port int) bool {
	if list == "any" {
		return true
	}
	for _, r := range strings.Split(list, ",") {
		from, to, found := strings.Cut(strings.Replace(r, "-", ":", 1), ":")
		if !found {
			to = from
		}
		a, err1 := strconv.Atoi(from)
		b, err2 := strconv.Atoi(to)
		if err1 == nil && err2 == nil && a <= port && port <= b {
			return true
		}
	}
	return false
}

// firewalldState lee la salida de firewall-cmd --list-all.
func firewalldState(out string, t Target) State {
	subnet, err := netip.ParsePrefix(t.Subnet)
	if err != nil {
		return Unknown
	}
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if l == "target: ACCEPT" {
			return Open
		}
		if v, ok := strings.CutPrefix(l, "ports: "); ok {
			for _, p := range strings.Fields(v) {
				if ports, ok := strings.CutSuffix(p, "/tcp"); ok && portIn(ports, t.Port) {
					return Open
				}
			}
		}
		if strings.HasPrefix(l, "rule ") && strings.HasSuffix(l, "accept") && strings.Contains(l, `protocol="tcp"`) &&
			portIn(attr(l, "port port"), t.Port) && (attr(l, "address") == "" || covers(attr(l, "address"), subnet)) {
			return Open
		}
	}
	return Blocked
}

func attr(rule, name string) string {
	_, v, ok := strings.Cut(rule, name+`="`)
	if !ok {
		return ""
	}
	v, _, _ = strings.Cut(v, `"`)
	return v
}

// ufwAllow va delante de las demas reglas, por si alguna bloquea el puerto.
func ufwAllow(t Target) []string {
	return []string{"ufw", "prepend", "allow", "from", t.Subnet, "to", "any", "port", strconv.Itoa(t.Port), "proto", "tcp", "comment", "Minecraft LAN Mode"}
}

func firewalldAllow(t Target, zone string) []string {
	rule := fmt.Sprintf(`rule family="ipv4" source address="%s" port port="%d" protocol="tcp" accept`, t.Subnet, t.Port)
	z := ""
	if zone != "" {
		z = " --zone=" + zone
	}
	add := "firewall-cmd" + z + " --add-rich-rule='" + rule + "'"
	return []string{"sh", "-c", add + " && " + add + " --permanent"}
}
