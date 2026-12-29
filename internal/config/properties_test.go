package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateKeepsOtherKeys(t *testing.T) {
	f := filepath.Join(t.TempDir(), "server.properties")
	os.WriteFile(f, []byte("#comentario\r\nlevel-type=minecraft\\:flat\r\nmotd=viejo\r\n"), 0o644)
	name := `Casa de Íñigo \o/ 🎮`
	if err := UpdateProperties(f, map[string]string{"motd": name, "server-port": "25570"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(f)
	if !strings.HasPrefix(string(raw), "#comentario\nlevel-type=minecraft\\:flat\n") {
		t.Errorf("se alteró otra línea:\n%s", raw)
	}
	p, err := ReadProperties(f)
	if err != nil || p["motd"] != name || p["server-port"] != "25570" || p["level-type"] != "minecraft:flat" {
		t.Errorf("%q %v", p, err)
	}
}

func TestEscapeRoundTrip(t *testing.T) {
	for _, s := range []string{" espacio", "a\nb", `\u00e9`, "a=b", "", `fin\`} {
		if got := unescape(strings.TrimLeft(escape(s), " ")); got != s {
			t.Errorf("%q -> %q", s, got)
		}
	}
}

func TestEULA(t *testing.T) {
	d := t.TempDir()
	if EULAAccepted(d) {
		t.Error("sin archivo no puede estar aceptada")
	}
	os.WriteFile(filepath.Join(d, "eula.txt"), []byte("eula=false\n"), 0o644)
	if EULAAccepted(d) {
		t.Error("eula=false no es aceptarla")
	}
	AcceptEULA(d)
	if !EULAAccepted(d) {
		t.Error("debería estar aceptada")
	}
}
