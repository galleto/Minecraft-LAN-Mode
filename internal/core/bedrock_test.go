package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBedrockReason(t *testing.T) {
	for v, ok := range map[[2]string]bool{{"paper", "26.4.1"}: true, {"paper", "1.20.5"}: true, {"paper", "1.20.4"}: false,
		{"paper", "26.4-rc-2"}: true, {"vanilla", "26.4.1"}: false, {"fabric", "26.4.1"}: true, {"neoforge", "1.21.1"}: false, {"forge", "26.4.1"}: false, {"purpur", "26.4.1"}: false} {
		if (BedrockReason(v[0], v[1]) == "") != ok {
			t.Error(v)
		}
	}
}

func TestBedrockSwitch(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	set, _ := s.Settings()
	set.Bedrock = true
	if _, err := s.UpdateSettings(set); err == nil {
		t.Fatal("Vanilla no puede")
	}
	s.profile.Provider = "paper"
	put(t, s.dir, "world/level.dat", "x")
	put(t, s.dir, "plugins/Geyser-Spigot-2.9.jar"+parked, "g")
	put(t, s.dir, "plugins/floodgate.jar", "f")
	put(t, s.dir, "plugins/GeyserSkinManager.jar", "otro")
	if path, err := s.UpdateSettings(set); err != nil || path == "" {
		t.Fatalf("debe copiar el mundo antes: %q %v", path, err)
	}
	if s.findPlugin("geyser", "") == "" || s.findPlugin("floodgate", "") == "" {
		t.Error("no encendió los plugins")
	}
	b, _, _ := Open(a.dataDir)
	if got, _ := b.Servers()[0].Settings(); !got.Bedrock {
		t.Error("no se guardó")
	}
	set.Bedrock = false
	if path, err := s.UpdateSettings(set); err != nil || path != "" {
		t.Fatal(path, err)
	}
	if s.findPlugin("geyser", "") != "" || get(s.dir, "plugins/floodgate.jar"+parked) != "f" || get(s.dir, "plugins/GeyserSkinManager.jar") != "otro" {
		t.Error("debe apagar solo los suyos, sin borrarlos")
	}
}

func TestConfigureBedrock(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	put(t, s.dir, "plugins/bStats/config.yml", "enabled: true\n")
	if err := s.configureBedrock(DefaultSettings(), 19140); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(s.dir, "plugins/Geyser-Spigot/config.yml"))
	for _, want := range []string{"port: 19140", "stun-discovery: false", "auth-type: floodgate", "endpoint: http://127.0.0.1:9"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("falta %s en\n%s", want, b)
		}
	}
	s.profile.Provider = "fabric"
	if err := s.configureBedrock(DefaultSettings(), 19140); err != nil {
		t.Fatal(err)
	}
	if got := get(s.dir, "config/Geyser-Fabric/config.yml"); !strings.Contains(got, "enable-metrics: false") || !strings.Contains(got, "port: 19140") {
		t.Error(got)
	}
	if get(s.dir, "plugins/bStats/config.yml") != "enabled: true\n" {
		t.Error("cambió la elección del usuario")
	}
}

func TestBedrockPlayers(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	var in strings.Builder
	s.state, s.stdin = Running, nopCloser{&in}
	if s.Player(WhitelistAdd, ".Ana_1") == nil || s.Player(Op, "..x") == nil || s.Player(Kick, ".") == nil {
		t.Error("nombre desconocido o no válido")
	}
	put(t, s.dir, "usercache.json", `[{"uuid":"00000000-0000-0000-0009-01f64f65c7c3","name":".Ana_1"}]`)
	for _, a := range []PlayerAction{WhitelistAdd, Op} {
		if err := s.Player(a, ".Ana_1"); err != nil {
			t.Error(err)
		}
	}
	if in.String() != "whitelist add .Ana_1\nop .Ana_1\n" {
		t.Errorf("%q", in.String())
	}
	s.addLine("[10:00:00 INFO]: .Ana_1 joined the game", DefaultSettings())
	if p := s.Snapshot().Players; len(p) != 1 || p[0] != ".Ana_1" {
		t.Error(p)
	}
}

func TestBedrockPortsAndFirewall(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	s.profile.Bedrock, s.profile.BedrockPort = true, DefaultPort+1
	if a.usedPorts(nil)[DefaultPort+1] != true || a.usedPorts(s)[DefaultPort+1] {
		t.Error("puertos")
	}
	s.port, s.bedrock = 25565, 19132
	if got := s.FirewallTarget(); got.Bedrock != 19132 {
		t.Errorf("%+v", got)
	}
	s.FirewallAllowed()
	if s.profile.BedrockFirewall != 19132 {
		t.Error("no recuerda el puerto")
	}
}

func TestOldDataFolderIsKept(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if d, _ := DefaultDataDir(); filepath.Base(d) != "CraftEnCasa" {
		t.Error(d)
	}
	os.MkdirAll(filepath.Join(home, "MinecraftLANMode", "servers"), 0o755)
	if d, _ := DefaultDataDir(); filepath.Base(d) != "MinecraftLANMode" {
		t.Error("quien ya usaba la app perdería de vista sus servidores: ", d)
	}
}

func TestLetBedrockIn(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	if !s.CanOfferBedrock() || !strings.Contains(s.BedrockAskText(), "Paper") {
		t.Error("Vanilla puede pasar a Paper")
	}
	s.profile.Provider = "paper"
	put(t, s.dir, "world/level.dat", "x")
	if err := s.LetBedrockIn(); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	v := s.Snapshot()
	if set, _ := s.Settings(); !set.Bedrock || v.Err != nil || !strings.Contains(v.Message, "Copia del mundo") {
		t.Errorf("%+v %+v", set, v)
	}
	if s.CanOfferBedrock() || s.LetBedrockIn() == nil {
		t.Error("ya está activado")
	}
	set := DefaultSettings()
	set.Bedrock = true
	if _, err := a.Create(CreateOptions{Settings: set, Provider: "forge", Version: "26.4.1", AcceptEULA: true}); err == nil {
		t.Error("Forge no puede")
	}
}
