package provider

import (
	"archive/zip"
	"context"
	"maps"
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
		if err != nil || len(all) == 0 {
			t.Fatalf("%s: %d versiones, %v", p.Name(), len(all), err)
		}
		t.Logf("%s: %d versiones, primera %+v, recomendada %s, última %s", p.Name(), len(all), all[0], Latest(all), all[len(all)-1].ID)
		for _, id := range []string{Latest(all), "1.21.11", "1.18.2", "1.8.8", "1.12.2"} {
			if _, ok := Find(all, id); !ok {
				continue
			}
			b, err := p.Resolve(ctx, id)
			if err != nil || b.Jar.Hash == "" || b.JavaMajor < 8 {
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

func TestPickNeo(t *testing.T) {
	got := pickNeo([]string{"0.25w14craftmine.5-beta", "20.2.3-beta", "21.0.10-beta", "21.0.167", "21.1.200", "21.1.201-beta", "26.4.0.33-beta", "26.4.1.7-beta", "26.5.0.0-alpha.1+snapshot-1"})
	want := map[string]string{"1.20.2": "20.2.3-beta", "1.21": "21.0.167", "1.21.1": "21.1.200", "26.4": "26.4.0.33-beta", "26.4.1": "26.4.1.7-beta"}
	if !maps.Equal(got, want) {
		t.Error(got)
	}
}

func TestOldVersions(t *testing.T) {
	for v, want := range map[string]string{"1.8": "log4j2_17-111.xml", "1.11.2": "log4j2_17-111.xml", "1.12": "log4j2_112-116.xml", "1.16.5": "log4j2_112-116.xml", "1.17.1": "", "1.18.1": "", "26.4.1": ""} {
		if x, _ := LogFix(v); x.Path != want {
			t.Error(v, x.Path)
		}
	}
	if !IsOld("1.18") || IsOld("1.18.1") || IsOld("26.1") || !IsOld("1.7.10") {
		t.Error("IsOld")
	}
	all := supported([]manifestVersion{{ID: "1.18.1", Type: "release"}, {ID: "1.18.1-rc3", Type: "snapshot"}, {ID: "1.8", Type: "release"}, {ID: "1.7.10", Type: "release"}, {ID: "1.7.9", Type: "release"}})
	if len(all) != 3 || all[2].ID != "1.7.10" {
		t.Error(all)
	}
}
