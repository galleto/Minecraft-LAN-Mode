package firewall

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var target = Target{Port: 25565, Java: "/x/java", Subnet: "192.168.1.0/24", Iface: "wlan0"}

func TestUFW(t *testing.T) {
	const drop = `DEFAULT_INPUT_POLICY="DROP"`
	rule := func(s string) string { return "### RULES ###\n### tuple ### " + s + "\n-A ufw-user-input ...\n" }
	for _, c := range []struct {
		rules, defaults string
		want            State
	}{
		{"", drop, Blocked},
		{"", `DEFAULT_INPUT_POLICY="ACCEPT"`, Open},
		{"", "", Unknown},
		{rule("allow tcp 25565 0.0.0.0/0 any 192.168.1.0/24 in"), drop, Open},
		{rule("allow any 25565 0.0.0.0/0 any 0.0.0.0/0 in"), drop, Open},
		{rule("allow tcp 25000:26000 0.0.0.0/0 any 192.168.0.0/16 in comment=6d"), drop, Open},
		{rule("allow tcp 25565 0.0.0.0/0 any 192.168.1.7 in"), drop, Blocked}, // un solo amigo
		{rule("allow tcp 25565 0.0.0.0/0 any 10.0.0.0/24 in"), drop, Blocked}, // otra red
		{rule("allow udp 25565 0.0.0.0/0 any 0.0.0.0/0 in"), drop, Blocked},   // otro protocolo
		{rule("allow tcp 25565 0.0.0.0/0 any 0.0.0.0/0 out"), drop, Blocked},  // salida
		{rule("allow tcp 25565 ::/0 any ::/0 in"), drop, Blocked},             // solo IPv6
		{rule("allow tcp 25565 0.0.0.0/0 any 0.0.0.0/0 in_eth9"), drop, Blocked},
		{rule("allow tcp 25565 0.0.0.0/0 any 0.0.0.0/0 in_wlan0"), drop, Open},
		{rule("deny tcp 25565 0.0.0.0/0 any 0.0.0.0/0 in") + rule("allow any any 0.0.0.0/0 any 0.0.0.0/0 in"), drop, Blocked},
		{rule("allow tcp 80 0.0.0.0/0 any 0.0.0.0/0 Apache - in"), drop, Blocked},
	} {
		if got := ufwState(c.rules, c.defaults, target); got != c.want {
			t.Errorf("%d, se esperaba %d, con %s", got, c.want, c.rules)
		}
	}
	if got := strings.Join(ufwAllow(target), " "); !strings.Contains(got, "from 192.168.1.0/24 to any port 25565 proto tcp") {
		t.Error(got)
	}
}

func TestFirewalld(t *testing.T) {
	list := func(ports, rich string) string {
		return "public (active)\n  target: default\n  services: ssh\n  ports: " + ports + "\n  rich rules: \n\t" + rich + "\n"
	}
	own := firewalldAllow(target, "public")[2]
	_, own, _ = strings.Cut(own, "'")
	own, _, _ = strings.Cut(own, "'")
	for in, want := range map[string]State{
		list("", ""): Blocked, list("1025-65535/udp 1025-65535/tcp", ""): Open, list("25565/udp", ""): Blocked,
		list("", own): Open, list("", strings.ReplaceAll(own, "192.168.1", "10.0.0")): Blocked,
		"trusted\n  target: ACCEPT\n": Open,
	} {
		if got := firewalldState(in, target); got != want {
			t.Errorf("%d, se esperaba %d, con %s", got, want, in)
		}
	}
}

func TestQuoting(t *testing.T) {
	x := target
	x.Java = `C:\Users\O'Hara\java.exe`
	if s := allowScript(x); !strings.Contains(s, `'C:\Users\O''Hara\java.exe'`) || !strings.Contains(s, "-RemoteAddress LocalSubnet") {
		t.Error(s)
	}
	if got := quote("/a b/it's"); got != `'/a b/it'\''s'` {
		t.Error(got)
	}
}

// Mira el firewall de verdad sin cambiarlo.
func TestCheckRuns(t *testing.T) {
	r := Check(target)
	t.Logf("%s: %+v, %s", runtime.GOOS, r, Shell(target))
	if runtime.GOOS == "windows" && r.State == Unknown && !underWine() {
		t.Error("no se pudo leer el firewall de Windows")
	}
}

func underWine() bool { return os.Getenv("WINEPREFIX") != "" }

// Cambia el firewall de verdad: solo en las maquinas desechables de GitHub.
func TestAllowForReal(t *testing.T) {
	if os.Getenv("LANMODE_FIREWALL_TEST") == "" || runtime.GOOS == "darwin" {
		t.Skip("cambia el firewall: LANMODE_FIREWALL_TEST=1")
	}
	x := target
	x.Port = 25599
	x.Java = filepath.Join(t.TempDir(), "java.exe")
	if err := os.WriteFile(x.Java, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// El aviso de Windows bloquea asi un programa al pulsar "Cancelar".
		run(t, powershell("New-NetFirewallRule -DisplayName prueba -Direction Inbound -Action Block -Protocol TCP -Program "+psQuote(longPath(x.Java))+" | Out-Null"))
		if r := Check(x); r.State != Blocked {
			t.Fatalf("con el bloqueo: %+v", r)
		}
		run(t, powershell(allowScript(x)))
		if r := Check(x); r.State != Open {
			t.Fatalf("después de permitir: %+v", r)
		}
		return
	}
	argv, err := Command(x)
	if err != nil {
		t.Skip(err)
	}
	run(t, append([]string{"sudo", "-n"}, argv...))
	out, err := exec.Command("sudo", "-n", "cat", "/etc/ufw/user.rules").Output()
	if err != nil || ufwState(string(out), `DEFAULT_INPUT_POLICY="DROP"`, x) != Open {
		t.Fatalf("la regla no quedó: %v\n%s", err, out)
	}
}

func run(t *testing.T, argv []string) {
	t.Helper()
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

// En GitHub, la carpeta temporal de Windows usa un nombre corto (RUNNER~1).
func TestLongPath(t *testing.T) {
	p := filepath.Join(t.TempDir(), "java.exe")
	os.WriteFile(p, nil, 0o755)
	got := longPath(p)
	t.Log(p, "->", got)
	if _, err := os.Stat(got); err != nil || runtime.GOOS == "windows" && strings.Contains(got, "~") {
		t.Errorf("%s: %v", got, err)
	}
	if longPath("/no/existe") != "/no/existe" {
		t.Error("debe devolver la misma ruta")
	}
}
