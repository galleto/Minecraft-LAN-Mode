package firewall

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Se prueba con el firewall de una red vacia y aparte: no toca el de este equipo.
func TestBrieflyScript(t *testing.T) {
	if exec.Command("unshare", "-rn", "iptables", "-w", "-L").Run() != nil {
		t.Skip("este sistema no deja crear una red aparte")
	}
	log := t.TempDir() + "/reglas"
	argv := []string{"unshare", "-rn", "/bin/sh", "-c", `ip link add v0 type veth peer name v1; ip addr add 192.0.2.2/24 dev v0; ip link set v0 up; ip link set v1 up; ip route add default via 192.0.2.1
iptables -N ufw-user-input; ip6tables -N ufw6-user-input
iptables -A ufw-user-input -p tcp --dport 24565 -j DROP
/bin/sh -c "$1" sh 24565 "$2" ufw "" 3>&1 | while read -r l; do iptables -S ufw-user-input > "$3"; ip6tables -S ufw6-user-input >> "$3"; echo "$l"; done
iptables -S ufw-user-input > "$3.fin"; ip6tables -S ufw6-user-input >> "$3.fin"`, "sh", brieflyScript}
	run := func(limit string, early bool) {
		os.Remove(log + ".fin")
		began := time.Now()
		release, err := holdOpen(context.Background(), append(append([]string{}, argv...), limit, log))
		if err != nil {
			t.Fatal(err)
		}
		during, _ := os.ReadFile(log)
		if s := string(during); strings.Count(s, "craftencasa-prueba") != 3 || !strings.Contains(s, "-s 192.0.2.1/32 -p udp") || strings.Index(s, "ACCEPT") > strings.Index(s, "DROP") {
			t.Errorf("durante la prueba:\n%s", s)
		}
		if !early {
			time.Sleep(1500 * time.Millisecond)
		}
		release()
		after, _ := os.ReadFile(log + ".fin")
		if s := string(after); strings.Contains(s, "craftencasa-prueba") || !strings.Contains(s, "DROP") {
			t.Errorf("al terminar:\n%s", s)
		}
		if time.Since(began) > 4*time.Second {
			t.Error("tardó demasiado en quitar el permiso")
		}
	}
	run("20", true) // al cerrar la prueba
	run("1", false) // al pasar el tiempo
}

func TestHoldOpenDenied(t *testing.T) {
	if _, err := holdOpen(context.Background(), []string{"sh", "-c", "exit 126"}); err != ErrDenied {
		t.Error(err)
	}
	if _, err := holdOpen(context.Background(), []string{"sh", "-c", "echo algo pasa >&2; exit 1"}); err == nil || !strings.Contains(err.Error(), "algo pasa") {
		t.Error(err)
	}
}
