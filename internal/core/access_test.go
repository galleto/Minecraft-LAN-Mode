//go:build !windows

package core

import (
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

func TestPersonalAddress(t *testing.T) {
	s := javaServer(t, true, true)
	running(s, true)
	e := &fakeEntry{}
	e.open.Store(true)
	s.mu.Lock()
	s.far, s.profile.FarPort = e, 24600
	s.mu.Unlock()
	if s.checkFar("Ana", "") == "" || strings.Join(names(s), ",") != "Ana" {
		t.Fatal("sin dirección personal no se entra, pero se avisa")
	}
	if _, err := s.FriendInvite("Ana"); err == nil {
		t.Error("no está en la lista")
	}
	if err := s.Player(WhitelistAdd, "Ana"); err != nil {
		t.Fatal(err)
	}
	text, err := s.FriendInvite("Ana")
	if err != nil || !strings.Contains(text, ".2001-db8--5.sslip.io:24600") || !strings.Contains(text, "Java 26.4.1") {
		t.Fatal(err, text)
	}
	if again, _ := s.FriendInvite("Ana"); again != text {
		t.Error("la dirección debe ser siempre la misma")
	}
	key := s.profile.Keys["Ana"]
	if len(key) != 16 || s.checkFar("Ana", key) != "" || s.checkFar("", key) != "" {
		t.Error("Ana no puede entrar")
	}
	for _, x := range [][2]string{{"ana", key}, {"Admin", key}, {"Ana", "x" + key}, {"Ana", ""}, {"", ""}, {".Ana", key}, {"Ana\n", key}} {
		if s.checkFar(x[0], x[1]) == "" {
			t.Errorf("se coló %q", x)
		}
	}
	put(t, s.dir, "ops.json", `[{"uuid":"x","name":"Ana"}]`)
	if s.checkFar("Ana", key) == "" {
		t.Error("un admin no premium no entra desde lejos")
	}
	if _, err := s.FriendInvite("Ana"); err == nil {
		t.Error("no se invita a un admin")
	}
	put(t, s.dir, "ops.json", `[]`)
	s.Player(WhitelistRemove, "Ana")
	if s.checkFar("Ana", key) == "" || len(s.profile.Keys) != 0 {
		t.Error("al quitarla, su dirección debe dejar de servir")
	}
	if r := s.app.Report(s, "entrar a "+key+".2001-db8--5.sslip.io:24600"); strings.Contains(r, key) || strings.Contains(r, "2001-db8") {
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
	if _, ok := s.openHome(set).(*PortBusyError); !ok {
		t.Error("no avisa del puerto ocupado")
	}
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
