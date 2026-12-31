package doorman

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// CanWifi: solo se ha comprobado con el servidor de Bedrock para Linux.
const CanWifi = true

// UDPPort es un puerto UDP que tiene abierto ese programa y que no es except; 0 si no hay.
func UDPPort(pid, except int) int {
	dir := fmt.Sprintf("/proc/%d/fd/", pid)
	files, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	mine := map[string]bool{}
	for _, f := range files {
		if to, err := os.Readlink(dir + f.Name()); err == nil && strings.HasPrefix(to, "socket:[") {
			mine[strings.Trim(to, "socket:[]")] = true
		}
	}
	for _, name := range []string{"udp6", "udp"} {
		f, err := os.Open("/proc/net/" + name)
		if err != nil {
			continue
		}
		defer f.Close()
		for lines := bufio.NewScanner(f); lines.Scan(); {
			x := strings.Fields(lines.Text()) // sl local remoto estado colas reloj reintentos uid espera inodo
			if len(x) < 10 || !mine[x[9]] {
				continue
			}
			_, hex, _ := strings.Cut(x[1], ":")
			if port, err := strconv.ParseUint(hex, 16, 16); err == nil && int(port) != except {
				return int(port)
			}
		}
	}
	return 0
}
