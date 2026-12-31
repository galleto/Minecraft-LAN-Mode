package firewall

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/lan"
)

// Las reglas van directas a las cadenas de ufw o a firewalld sin --permanent: no tocan las
// guardadas y desaparecen al reiniciar. Tambien se deja pasar la respuesta del modem al
// buscarlo, que muchos mandan desde un puerto cualquiera.
// Lo primero que se escribe tiene que ser "listo": el iptables de Ubuntu 22.04 tambien enseña la regla.
const brieflyScript = `
port=$1 limit=$2 kind=$3 zone=$4
modems=$(ip -4 route show default | sed -n 's/.* via \([0-9.]*\).*/\1/p' | sort -u)
ufw() {
  iptables -w "$1" ufw-user-input -p tcp --dport "$port" -m comment --comment craftencasa-prueba -j ACCEPT
  ip6tables -w "$1" ufw6-user-input -p tcp --dport "$port" -m comment --comment craftencasa-prueba -j ACCEPT
  for modem in $modems; do
    iptables -w "$1" ufw-user-input -s "$modem" -p udp --dport 1024:65535 -m comment --comment craftencasa-prueba -j ACCEPT
  done
}
fwd() {
  firewall-cmd $zone "--$1-port=$port/tcp" $2 && firewall-cmd $zone "--$1-source-port=1900/udp" $2
}
undo() { if [ "$kind" = ufw ]; then ufw -D; else fwd remove; fi >/dev/null 2>&1; }
trap undo EXIT
trap 'exit 0' HUP INT TERM
if [ "$kind" = ufw ]; then ufw -I >/dev/null 2>&1; iptables -w -C ufw-user-input -p tcp --dport "$port" -m comment --comment craftencasa-prueba -j ACCEPT >/dev/null || exit 1
else fwd add "--timeout=$limit" >/dev/null || exit 1; fi
echo listo
timeout "$limit" cat >/dev/null
`

func needsPermission() bool {
	if hasUFW() {
		return true
	}
	_, iface := lan.Main()
	_, ok := firewalldZone(context.Background(), iface)
	return ok
}

func openBriefly(ctx context.Context, port int, limit time.Duration, _ string, admin []string) (func(), error) {
	kind, zone := "", ""
	_, iface := lan.Main()
	if hasUFW() {
		kind = "ufw"
	} else if z, ok := firewalldZone(ctx, iface); ok {
		if kind = "firewalld"; z != "" {
			zone = "--zone=" + z
		}
	} else {
		return func() {}, nil
	}
	if admin == nil {
		if _, err := exec.LookPath("pkexec"); err != nil {
			return nil, errors.New(idioma.T("falta pkexec para pedir permiso; usa ./start.sh --cli"))
		}
		admin = []string{"pkexec"}
	}
	return holdOpen(ctx, append(append([]string{}, admin...), "/bin/sh", "-c", brieflyScript, "sh",
		strconv.Itoa(port), strconv.Itoa(int(limit.Seconds())), kind, zone))
}

// holdOpen arranca el proceso que guarda el permiso. Al cerrarle la entrada, lo quita.
func holdOpen(ctx context.Context, argv []string) (func(), error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var problem strings.Builder
	cmd.Stderr = &problem
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	ready, gone := make(chan bool, 1), make(chan error, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		ready <- strings.TrimSpace(line) == "listo"
		io.Copy(io.Discard, out)
		gone <- cmd.Wait()
	}()
	release := func() {
		in.Close()
		select {
		case <-gone:
		case <-time.After(5 * time.Second): // el propio proceso termina por tiempo
		}
	}
	select {
	case ok := <-ready:
		if ok {
			return release, nil
		}
		in.Close()
		err := <-gone
		if denied(err, "") {
			return nil, ErrDenied
		}
		return nil, errors.New(idioma.T("no se pudo abrir el firewall: ") + strings.Join(strings.Fields(problem.String()), " "))
	case <-ctx.Done():
		in.Close()
		return nil, ctx.Err()
	}
}
