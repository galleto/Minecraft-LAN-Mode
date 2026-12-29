package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineUUID(t *testing.T) {
	// Valor conocido de Minecraft para "Notch" en modo no premium.
	if got := offlineUUID("Notch"); got != "b50ad385-829d-3141-a216-7e7d7539ba7f" {
		t.Error(got)
	}
}

func TestNonPremiumPlayers(t *testing.T) {
	_, s := newTestServer(t, "26.4.1")
	var in strings.Builder
	s.state, s.stdin = Running, nopCloser{&in}
	list := filepath.Join(s.dir, "whitelist.json")
	// Entrada incorrecta, como la que deja el comando de Minecraft.
	os.WriteFile(list, []byte(`[{"uuid":"00000000-0000-4000-8000-000000000000","name":"galleto"}]`), 0o644)
	if err := s.Player(WhitelistAdd, "Galleto"); err != nil {
		t.Fatal(err)
	}
	got, _ := readPlayers(list)
	if len(got) != 1 || got[0] != (playerEntry{offlineUUID("Galleto"), "Galleto"}) || in.String() != "whitelist reload\n" {
		t.Errorf("%+v %q", got, in.String())
	}
	if err := s.Command("/whitelist add Galannd"); err != nil {
		t.Fatal(err)
	}
	if got, _ = readPlayers(list); len(got) != 2 || got[1].UUID != offlineUUID("Galannd") {
		t.Errorf("desde la consola: %+v", got)
	}
	s.Command("whitelist remove Galannd")
	if s.Player(Op, "Galleto") == nil {
		t.Error("no debe dar op a quien nunca ha entrado")
	}
	os.WriteFile(filepath.Join(s.dir, "usercache.json"), []byte(`[{"uuid":"`+offlineUUID("Galleto")+`","name":"Galleto","expiresOn":"x"}]`), 0o644)
	if s.Player(Op, "galleto") == nil {
		t.Error("otras mayúsculas son otro jugador")
	}
	if err := s.Player(Op, "Galleto"); err != nil || !strings.HasSuffix(in.String(), "op Galleto\n") {
		t.Errorf("%v %q", err, in.String())
	}
	if err := s.Player(WhitelistRemove, "Galleto"); err != nil {
		t.Fatal(err)
	}
	if got, _ := readPlayers(list); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}
