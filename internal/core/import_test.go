package core

import (
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/galleto/Minecraft-LAN-Mode/internal/world"
)

// sampleWorld tiene lo minimo: Data{LevelName:"Isla", hardcore:1}.
func sampleWorld(t *testing.T) *world.World {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "isla")
	os.MkdirAll(filepath.Join(dir, "region"), 0o755)
	f, _ := os.Create(filepath.Join(dir, "level.dat"))
	z := gzip.NewWriter(f)
	z.Write([]byte("\x0a\x00\x00\x0a\x00\x04Data\x08\x00\x09LevelName\x00\x04Isla\x01\x00\x08hardcore\x01\x00\x00"))
	z.Close()
	f.Close()
	os.WriteFile(filepath.Join(dir, "region", "r.mca"), []byte("x"), 0o644)
	w, err := world.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestCreateFromWorld(t *testing.T) {
	a, _ := newTestServer(t, "26.4.1")
	o := CreateOptions{Settings: DefaultSettings(), Provider: "vanilla", Version: "26.4.1", AcceptEULA: true}
	s, err := a.CreateFromWorld(context.Background(), o, sampleWorld(t), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := os.ReadFile(filepath.Join(s.dir, "server.properties"))
	if !s.HasWorld() || !strings.Contains(string(props), "hardcore=true") || !strings.Contains(string(props), "white-list=false") {
		t.Errorf("mundo %v, ajustes:\n%s", s.HasWorld(), props)
	}

	before, _ := os.ReadDir(a.serversDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.CreateFromWorld(ctx, o, sampleWorld(t), "", nil); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if after, _ := os.ReadDir(a.serversDir()); len(after) != len(before) || a.Active() {
		t.Error("cancelar dejó restos")
	}
}
