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

// Allow vuelve a abrir este mismo programa con permiso, como hace con la app.
func TestMain(m *testing.M) {
	if code, ok := Helper(os.Args[1:]); ok {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func TestWindowsRules(t *testing.T) {
	x := Target{Port: 25565, Java: `C:\Java\java.exe`}
	on := winPolicy{on: true, profiles: 2}
	ok := winRule{inbound: true, allow: true, enabled: true, protocol: 6, profiles: allProfiles, program: `c:\java\JAVA.exe`, ports: "25565", remote: "LocalSubnet"}
	with := func(f func(*winRule)) winRule { r := ok; f(&r); return r }
	block := with(func(r *winRule) { r.allow, r.ports, r.remote = false, "*", "*" })
	for i, c := range []struct {
		p     winPolicy
		rules []winRule
		want  State
	}{
		{winPolicy{}, []winRule{block}, Open},
		{on, nil, Blocked},
		{winPolicy{on: true, open: true, profiles: 2}, nil, Open},
		{winPolicy{on: true, open: true, profiles: 2}, []winRule{block}, Blocked},
		{winPolicy{on: true, blockAll: true, profiles: 2}, []winRule{ok}, Blocked},
		{on, []winRule{ok}, Open},
		{on, []winRule{ok, block}, Blocked},
		{on, []winRule{ok, with(func(r *winRule) { r.allow, r.enabled = false, false })}, Open},
		{on, []winRule{with(func(r *winRule) { r.program, r.ports, r.protocol, r.remote = "", "", 256, "*" })}, Open},
		{on, []winRule{with(func(r *winRule) { r.ports = "80, 25000-26000" })}, Open},
		{on, []winRule{with(func(r *winRule) { r.ports = "RPC" })}, Blocked},
		{on, []winRule{with(func(r *winRule) { r.profiles = 4 })}, Blocked},
		{on, []winRule{with(func(r *winRule) { r.protocol = 17 })}, Blocked},
		{on, []winRule{with(func(r *winRule) { r.inbound = false })}, Blocked},
		{on, []winRule{with(func(r *winRule) { r.remote = "10.0.0.7" })}, Blocked},
		{on, []winRule{with(func(r *winRule) { r.program = `C:\otro.exe` })}, Blocked},
		{on, []winRule{with(func(r *winRule) { r.service = "x" }), with(func(r *winRule) { r.pkg = "x" })}, Blocked},
	} {
		if got := windowsState(c.p, c.rules, x); got != c.want {
			t.Errorf("caso %d: %d, se esperaba %d", i, got, c.want)
		}
	}
}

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

func TestBedrockPort(t *testing.T) {
	x := target
	x.Bedrock = 19132
	on := winPolicy{on: true, profiles: 2}
	win := func(port string, proto int) winRule {
		return winRule{inbound: true, allow: true, enabled: true, protocol: proto, profiles: allProfiles, ports: port}
	}
	java, tcp, udp := win("25565", 6), win("19132", 6), win("19132", 17)
	if windowsState(on, []winRule{java, tcp}, x) != Blocked || windowsState(on, []winRule{java, tcp, udp}, x) != Open {
		t.Error("Windows: hacen falta los tres")
	}
	line := func(proto, port string) string {
		return "### tuple ### allow " + proto + " " + port + " 0.0.0.0/0 any 192.168.1.0/24 in\n"
	}
	const drop = "DEFAULT_INPUT_POLICY=DROP"
	if some := line("tcp", "25565") + line("tcp", "19132"); ufwState(some, drop, x) != Blocked || ufwState(some+line("udp", "19132"), drop, x) != Open {
		t.Error("ufw: hacen falta los tres")
	}
	if got := ufwAllow(x); len(got) != 3 || strings.Count(got[2], "ufw prepend allow from 192.168.1.0/24") != 3 {
		t.Error(got)
	}
	if got := firewalldAllow(x, "")[2]; strings.Count(got, "--permanent") != 3 || !strings.Contains(got, `port="19132" protocol="udp"`) {
		t.Error(got)
	}
}

func TestQuoting(t *testing.T) {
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
	x.Port, x.Bedrock = 25599, 25598
	x.Java = filepath.Join(t.TempDir(), "java.exe")
	if err := os.WriteFile(x.Java, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		allowForReal(t, x)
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

func TestOnlyBedrock(t *testing.T) {
	h := Target{Port: 19132, Bedrock: 19132}.holes()
	if len(h) != 2 || h[0] != (hole{19132, "tcp"}) || h[1] != (hole{19132, "udp"}) {
		t.Error(h)
	}
}
