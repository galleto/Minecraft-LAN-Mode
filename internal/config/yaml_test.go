package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateYAML(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x", "config.yml")
	set := func() error {
		return UpdateYAML(p, YAMLValue{"bedrock.port", 19133}, YAMLValue{"bedrock.signaling.stun", false}, YAMLValue{"name", "Casa: \"ñ\" #1"})
	}
	if err := set(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("# cabecera\nbedrock:\n  # el puerto\n  port: 1 # aqui\n  otro: [a, b]\nname: x\nempty:\n"), 0o644)
	if err := set(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	for _, want := range []string{"# cabecera", "# el puerto", "port: 19133 # aqui", "otro: [a, b]", "stun: false", "Casa: ", "empty:"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("falta %q en\n%s", want, b)
		}
	}
	for _, bad := range []string{"bedrock: [1", "- a\n- b\n", "bedrock: 3\n"} {
		os.WriteFile(p, []byte(bad), 0o644)
		if set() == nil {
			t.Errorf("aceptó %q", bad)
		}
		if b, _ := os.ReadFile(p); string(b) != bad {
			t.Error("cambió un archivo dañado")
		}
	}
}
