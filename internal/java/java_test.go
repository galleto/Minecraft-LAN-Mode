package java

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestParseMajor(t *testing.T) {
	for out, want := range map[string]int{
		`openjdk version "25.0.5.1" 2026-10-20`: 25, `java version "1.8.0_401"`: 8, `openjdk version "27"`: 27, "nada": 0,
	} {
		if got := parseMajor(out); got != want {
			t.Errorf("%q = %d", out, got)
		}
	}
}

func TestExtractCannotEscape(t *testing.T) {
	d := t.TempDir()
	src, dst := filepath.Join(d, "x.tar.gz"), filepath.Join(d, "dst")
	f, _ := os.Create(src)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "../fuera", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
	tw.Write([]byte("x"))
	tw.Close()
	gz.Close()
	f.Close()
	os.Mkdir(dst, 0o755)
	if extract(src, dst) == nil {
		t.Error("debería rechazar ../fuera")
	}
	if _, err := os.Stat(filepath.Join(d, "fuera")); err == nil {
		t.Error("escribió fuera de la carpeta")
	}
}
