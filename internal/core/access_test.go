//go:build !windows

package core

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func running(s *Server, offline bool) *strings.Builder {
	b := &strings.Builder{}
	s.mu.Lock()
	s.state, s.stdin, s.offline, s.port = Running, nopCloser{b}, offline, 24565
	s.mu.Unlock()
	return b
}

func javaServer(t *testing.T, remote, offline bool) *Server {
	a, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	set := DefaultSettings()
	set.Remote, set.NonPremium = remote, offline
	s, err := a.Create(CreateOptions{Settings: set, Provider: "paper", Version: "26.4.1", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func names(s *Server) (out []string) {
	for _, k := range s.Snapshot().Knocks {
		out = append(out, k.Name)
	}
	return
}

func TestRefusedLines(t *testing.T) {
	s := javaServer(t, false, true)
	running(s, true)
	set, _ := s.Settings()
	for line, want := range map[string]string{
		"[15:01:01] [Server thread/INFO]: Disconnecting Ana_1 (/127.0.0.1:57174): You are not white-listed on this server!":                                                                                "Ana_1",
		"[15:01:27 INFO]: Disconnecting .Ana2 (/192.168.1.9:41626): You are not white-listed on this server!":                                                                                              ".Ana2",
		"[15:01:27] [Server thread/INFO] [net.minecraft.server/]: Disconnecting Ana3 (/[2001:db8::5]:41626): You are not white-listed on this server!":                                                     "Ana3",
		"[15:01:27] [Server thread/INFO]: Disconnecting com.mojang.authlib.GameProfile@3b1c[id=<null>,name=Ana4,properties={},legacy=false] (/192.168.1.9:41626): You are not whitelisted on this server!": "Ana4",
		"[15:01:27 INFO]: <Leo> Disconnecting Malo (/1.1.1.1:1): You are not white-listed on this server!":                                                                                                 "",
		"[15:01:27 INFO]: Disconnecting Leo (/1.1.1.1:1): Timed out":                                                                                                                                       "",
	} {
		s.addLine(line, set)
		got := strings.Join(names(s), ",")
		if got != want {
			t.Errorf("%q: %q", line, got)
		}
		s.Forget(want)
	}
}

func TestLetIn(t *testing.T) {
	s := javaServer(t, false, true)
	sent := running(s, true)
	set, _ := s.Settings()
	refuse := func(name string) {
		s.addLine("[1:1:1 INFO]: UUID of player "+name+" is 00000000-0000-0000-0009-01f0b4c1d2e3", set)
		s.addLine("[1:1:1 INFO]: Disconnecting "+name+" (/192.168.1.9:4): You are not white-listed on this server!", set)
	}
	refuse(".Ana")
	refuse(".Ana")
	if len(names(s)) != 1 {
		t.Error("repite el aviso")
	}
	if err := s.Player(WhitelistAdd, ".Ana"); err != nil {
		t.Fatal("un jugador de Bedrock que acaba de intentarlo se puede aceptar: ", err)
	}
	if !strings.Contains(get(s.dir, "whitelist.json"), "00000000-0000-0000-0009-01f0b4c1d2e3") || !strings.Contains(sent.String(), "whitelist reload") || len(names(s)) != 0 {
		t.Error(get(s.dir, "whitelist.json"), sent)
	}
	refuse("Malo")
	if err := s.Player(Ban, "Malo"); err != nil || len(s.Blocked()) != 1 {
		t.Fatal(err)
	}
	if refuse("Malo"); len(names(s)) != 0 {
		t.Error("un bloqueado no debe volver a avisar")
	}
	s.Player(WhitelistAdd, "Leo")
	s.Player(Ban, "Leo")
	if list, _ := s.Allowed(); len(list) != 1 || list[0].Name != ".Ana" {
		t.Error("bloquear debe sacarlo de la lista", list)
	}
	if s.Player(Pardon, "malo"); len(s.Blocked()) != 1 {
		t.Error("no se desbloqueó")
	}
	for i := range 40 {
		refuse("X" + strings.Repeat("x", i%15))
	}
	if n := len(names(s)); n > maxKnocks {
		t.Error("demasiados avisos", n)
	}
}

// La direccion es la misma para todos; lo que no se puede copiar es la casa de cada uno.
func TestOneAddress(t *testing.T) {
	s := javaServer(t, true, true)
	running(s, true)
	ana, other, third := netip.MustParsePrefix("2001:db8:1::/64"), netip.MustParsePrefix("2001:db8:2::/64"), netip.MustParsePrefix("2001:db8:3::/64")
	enters := func(name string, home netip.Prefix) bool { return s.checkFar(name, "2001-db8--5", home) == "" }
	if !enters("", ana) {
		t.Error("debe poder ver el servidor en su lista")
	}
	if enters("Ana", ana) || strings.Join(names(s), ",") != "Ana" {
		t.Fatal("la primera vez no entra, pero avisa")
	}
	if KnockWarn(s.Snapshot().Knocks[0]) != "" {
		t.Error("alguien nuevo no necesita más aviso")
	}
	if err := s.Player(WhitelistAdd, "Ana"); err != nil {
		t.Fatal(err)
	}
	if !enters("Ana", ana) || len(names(s)) != 0 {
		t.Error("ya aceptada, entra sin avisar otra vez")
	}
	// Otro escribe su nombre: no pasa, y el dueño ve que no es lo de siempre.
	if enters("Ana", other) || enters("ana", ana) || enters(".Ana", ana) || enters("Ana\n", ana) || enters("Ana", netip.Prefix{}) {
		t.Error("se coló alguien con el nombre de Ana")
	}
	s.Forget("Ana")
	enters("Ana", other)
	if k := s.Snapshot().Knocks; len(k) != 1 || !k[0].Known || KnockWarn(k[0]) == "" {
		t.Error("no avisa de que viene de otro lugar", k)
	}
	// Mientras se decide, un tercero no puede ponerse en su lugar.
	enters("Ana", third)
	if k := s.Snapshot().Knocks; len(k) != 1 || !k[0].Twice || k[0].home != other {
		t.Error(k)
	}
	s.Player(WhitelistAdd, "Ana")
	if !enters("Ana", ana) || !enters("Ana", other) || enters("Ana", third) {
		t.Error("solo valen las dos casas aceptadas", s.profile.Homes)
	}
	s.Forget("Ana")
	// Agregada a mano: su primera vez tambien se confirma.
	s.Player(WhitelistAdd, "Leo")
	if enters("Leo", ana) || !s.Snapshot().Knocks[0].Known {
		t.Error("Leo debe confirmarse")
	}
	for i := range 9 {
		enters("Ana", netip.PrefixFrom(netip.AddrFrom16([16]byte{0x20, 1, 13, 184, 9, byte(i)}), 64))
		s.Player(WhitelistAdd, "Ana")
	}
	if len(s.profile.Homes["Ana"]) != maxHomes {
		t.Error("recuerda demasiadas casas")
	}
	back, err := json.Marshal(s.profile)
	if err != nil || !strings.Contains(string(back), `"homes"`) {
		t.Error(err, string(back))
	}
	now := s.profile.Homes["Ana"][0]
	put(t, s.dir, "ops.json", `[{"uuid":"x","name":"Ana"}]`)
	if enters("Ana", now) {
		t.Error("un admin no premium no entra desde lejos")
	}
	put(t, s.dir, "ops.json", `[]`)
	if !enters("Ana", now) {
		t.Error("ya no es admin")
	}
	s.Player(WhitelistRemove, "Ana")
	if enters("Ana", now) || len(s.profile.Homes["Ana"]) != 0 {
		t.Error("al quitarla hay que volver a aceptarla")
	}
	// Las invitaciones de la v1.3.0-beta siguen sirviendo, solo con su nombre.
	s.profile.Keys = map[string]string{"Eva": "abcdefghijklmnop"}
	if s.checkFar("Eva", "abcdefghijklmnop", third) != "" || s.checkFar("Malo", "abcdefghijklmnop", third) == "" {
		t.Error("dirección de antes")
	}
	v := s.Snapshot()
	v.FarAddress, v.FarPort = "2001-db8--5.sslip.io", 24600
	if text := FarInvite(v); !strings.Contains(text, "\n2001-db8--5.sslip.io:24600\n") || !strings.Contains(text, "Java 26.4.1") {
		t.Error(text)
	}
	if r := s.app.Report(s, "entrar a 2001-db8--5.sslip.io:24600"); strings.Contains(r, "2001") {
		t.Error("el reporte enseña la dirección")
	}
}

func TestBedrockKnock(t *testing.T) {
	old := nameless
	nameless = time.Millisecond
	defer func() { nameless = old }()
	s := farServer(t)
	sent := running(s, false)
	put(t, s.dir, "allowlist.json", `[{"ignoresPlayerLimit":false,"name":"Mi Hermana"},{"name":"Viejo","xuid":"7"}]`)
	s.bedrockKnock("mi hermana", "5", true)
	s.bedrockKnock("Nombre Nuevo", "7", true)
	if len(names(s)) != 0 {
		t.Error("ya estaban en la lista", names(s))
	}
	s.bedrockKnock("MitsuhaTi", "9", true)
	s.bedrockKnock(`malo" x`, "9", true)
	if got := strings.Join(names(s), ","); got != "MitsuhaTi," {
		t.Errorf("%q", got)
	}
	if err := s.Player(WhitelistAdd, "MitsuhaTi"); err != nil || !strings.Contains(sent.String(), `allowlist add "MitsuhaTi"`) {
		t.Error(err, sent)
	}
	list, err := s.Allowed()
	if err != nil || len(list) != 2 || !list[0].NotYet || list[1].NotYet {
		t.Error(list, err)
	}
	if err := s.Player(Ban, "Viejo"); err != nil || !strings.Contains(sent.String(), `allowlist remove "Viejo"`) {
		t.Error(err, sent)
	}
}

// Un servidor local, de principio a fin: el portero esta en el puerto de siempre y el aviso
// solo sale con la lista encendida.
func TestHomeKnock(t *testing.T) {
	oldPort := wifiPort
	wifiPort = 0
	defer func() { wifiPort = oldPort }()
	s := farServer(t)
	running(s, false)
	set, err := s.Settings()
	if err != nil {
		t.Fatal(err)
	}
	set.Remote, set.Whitelist, set.Port = false, true, 28431
	s.mu.Lock()
	s.profile.Provider = "bedrock"
	s.mu.Unlock()
	if err := s.write(set); err != nil {
		t.Fatal(err)
	}
	if err := s.openHome(set); err != nil {
		t.Skip(err)
	}
	defer s.home.Close()
	if s.wifi != nil {
		defer s.wifi.Close()
	}
	if got, err := s.Settings(); err != nil || got.Port != 28431 || s.inner == 28431 {
		t.Error("el usuario debe seguir viendo su puerto", got.Port, s.inner, err)
	}
	first, before := s.home, s.inner
	if err := s.openHome(set); err != nil || s.home != first || s.inner == before {
		t.Error("al despertar sigue el mismo portero, con otro puerto detrás", err)
	}
	s.home = nil // como si fuera de otro programa
	if _, ok := s.openHome(set).(*PortBusyError); !ok {
		t.Error("no avisa del puerto ocupado")
	}
	s.home = first
	s.bedrockKnock("MitsuhaTi", "9", false)
	if v := s.Snapshot(); len(v.Knocks) != 1 || v.Knocks[0].Name != "MitsuhaTi" || v.Knocks[0].Far {
		t.Errorf("%+v", v.Knocks)
	}
	s.Forget("MitsuhaTi")
	set.Whitelist = false
	if err := s.write(set); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Settings(); got.Port != 28431 {
		t.Error("guardar cambió el puerto", got.Port)
	}
	s.bedrockKnock("MitsuhaTi", "9", false)
	if len(s.Snapshot().Knocks) != 0 {
		t.Error("sin lista entra cualquiera: no hay nada que avisar")
	}
}
