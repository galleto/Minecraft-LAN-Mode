package firewall

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestHelperArguments(t *testing.T) {
	for _, args := range [][]string{{helperFlag}, {helperFlag, "0", "0", `C:\\x`}, {helperFlag, "25565", "0", `C:\\no\\existe.exe`}, {helperFlag, "25565", "19132", "java.exe"},
		{brieflyFlag}, {brieflyFlag, "80", "60", "1", "x", "x"}, {brieflyFlag, "24565", "999999", "1", "x", "x"}, {brieflyFlag, "24565", "60", "1", "x", `C:\\otro.exe`}} {
		if code, ok := Helper(args); !ok || code != 2 {
			t.Error(args, code, ok)
		}
	}
	if _, ok := Helper([]string{"--data", "x"}); ok {
		t.Error("la app normal no debe entrar aqui")
	}
}

func allowForReal(t *testing.T, x Target) {
	netsh := func(args ...string) {
		if out, err := exec.Command("netsh", append([]string{"advfirewall", "firewall"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	// El aviso de Windows bloquea asi un programa al pulsar "Cancelar". La otra regla se
	// llama igual, pero es de otro programa: no se debe tocar.
	java := longPath(x.Java)
	netsh("add", "rule", "name=prueba", "dir=in", "action=block", "protocol=TCP", "program="+java)
	other := x
	other.Java = filepath.Join(filepath.Dir(java), "otro.exe")
	other.Bedrock = 0 // su regla es solo TCP
	netsh("add", "rule", "name=prueba", "dir=in", "action=allow", "protocol=TCP", "program="+other.Java)
	if r := Check(x); r.State != Blocked {
		t.Fatalf("con el bloqueo: %+v", r)
	}
	for range 2 { // la segunda vez sustituye su propia regla
		if err := Allow(x); err != nil {
			t.Fatal(err)
		}
		if r := Check(x); r.State != Open {
			t.Fatalf("después de permitir: %+v", r)
		}
	}
	if r := Check(other); r.State != Open {
		t.Fatalf("se perdió la regla de otro programa: %+v", r)
	}
	brieflyForReal(t)
}

func brieflyForReal(t *testing.T) {
	exists := func() bool {
		return exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name="+brieflyRule).Run() == nil
	}
	for _, limit := range []time.Duration{time.Minute, 3 * time.Second} { // al cerrar y al pasar el tiempo
		release, err := OpenBriefly(context.Background(), 24565, limit, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !exists() {
			t.Error("no puso la regla temporal")
		}
		if limit < time.Minute {
			time.Sleep(limit + 2*time.Second)
			if exists() {
				t.Error("la regla temporal no caducó")
			}
		}
		release()
		if exists() {
			t.Error("la regla temporal sigue puesta")
		}
	}
}
