package provider

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Pregunta a las APIs de verdad. Solo con LANMODE_ONLINE=1.
func TestOnline(t *testing.T) {
	if os.Getenv("LANMODE_ONLINE") == "" {
		t.Skip("necesita internet: LANMODE_ONLINE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, p := range All() {
		all, err := p.Versions(ctx, true)
		if err != nil || len(all) < 20 {
			t.Fatalf("%s: %d versiones, %v", p.Name(), len(all), err)
		}
		t.Logf("%s: %d versiones, primera %+v, recomendada %s, última %s", p.Name(), len(all), all[0], Latest(all), all[len(all)-1].ID)
		for _, id := range []string{Latest(all), "1.21.11", "1.18.2"} {
			b, err := p.Resolve(ctx, id)
			if err != nil || b.Jar.Hash == "" || b.JavaMajor < 17 {
				t.Errorf("%s %s: %+v %v", p.Name(), id, b, err)
			}
			t.Logf("%s %s: Java %d, %s", p.Name(), id, b.JavaMajor, b.Jar.URL)
		}
	}
}

func TestAddToZip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.jar")
	f, _ := os.Create(path)
	z := zip.NewWriter(f)
	w, _ := z.Create("a.txt")
	w.Write([]byte("hola"))
	z.Close()
	f.Close()
	if err := addToZip(path, "install.properties", "v=1\n"); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 2 || r.File[0].Name != "a.txt" || r.File[1].Name != "install.properties" {
		t.Errorf("contenido: %v", r.File)
	}
}

func TestLatestSkipsBeta(t *testing.T) {
	all := []Version{{ID: "26.5-snapshot-1", Snapshot: true}, {ID: "26.4.1", Beta: true}, {ID: "26.3"}}
	if got := Latest(all); got != "26.3" {
		t.Errorf("recomendada %q", got)
	}
	if got := Latest(all[:2]); got != "26.4.1" {
		t.Errorf("sin otra: %q", got)
	}
}
