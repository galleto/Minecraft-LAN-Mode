package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPremiumUUID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Notch" {
			http.Error(w, "{}", 404)
			return
		}
		w.Write([]byte(`{"id":"069a79f444e94726a5befca90e38aaf5","name":"Notch"}`))
	}))
	defer srv.Close()
	old := profileURL
	profileURL = srv.URL + "/"
	defer func() { profileURL = old }()
	if id, err := premiumUUID(context.Background(), "Notch"); err != nil || id != "069a79f4-44e9-4726-a5be-fca90e38aaf5" {
		t.Error(id, err)
	}
	if _, err := premiumUUID(context.Background(), "nadie"); err == nil || !strings.Contains(err.Error(), "no existe") {
		t.Error(err)
	}
}

func withWorld(t *testing.T, s *Server) {
	t.Helper()
	os.MkdirAll(filepath.Join(s.dir, "world"), 0o755)
	if err := os.WriteFile(filepath.Join(s.dir, "world", "level.dat"), []byte("mundo"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestDelete(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	_, other := a, s
	other, err := a.Create(CreateOptions{Settings: DefaultSettings(), Provider: "vanilla", Version: "1.21", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	withWorld(t, s)
	withWorld(t, other)

	s.state = Running
	if _, err := a.Delete(s, true); err == nil || !exists(s.dir) {
		t.Fatal("borró un servidor encendido")
	}
	s.state = Stopped

	path, err := a.Delete(s, true)
	if err != nil || !exists(path) {
		t.Fatalf("copia %q: %v", path, err)
	}
	if exists(s.dir) || a.Has(s) || !exists(filepath.Join(other.dir, "world", "level.dat")) || !a.Has(other) {
		t.Error("no borró justo lo que debía")
	}
	if path, err := a.Delete(other, false); err != nil || path != "" {
		t.Error(path, err)
	}
	if left, _ := os.ReadDir(a.serversDir()); len(left) != 0 {
		t.Errorf("quedaron restos: %v", left)
	}
}

func TestDeleteNeverLeavesTheApp(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	outside := t.TempDir()
	precious := filepath.Join(outside, "importante.txt")
	os.WriteFile(precious, []byte("x"), 0o644)

	for _, bad := range []*Server{
		newServer(a, "x", outside, profile{}),
		newServer(a, "..", filepath.Join(a.serversDir(), ".."), profile{}),
		newServer(a, "", a.serversDir(), profile{}),
		newServer(a, ".", a.serversDir(), profile{}),
	} {
		if _, err := a.Delete(bad, false); err == nil {
			t.Errorf("aceptó borrar %q", bad.dir)
		}
	}
	// Un enlace dentro del servidor se quita, pero no lo que hay al otro lado.
	if err := os.Symlink(outside, filepath.Join(s.dir, "enlace")); err == nil {
		if _, err := a.Delete(s, false); err != nil {
			t.Error(err)
		}
		// La carpeta entera del servidor es un enlace: se rechaza.
		link := filepath.Join(a.serversDir(), "mc-enlace")
		os.Symlink(outside, link)
		if _, err := a.Delete(newServer(a, "mc-enlace", link, profile{}), false); err == nil {
			t.Error("aceptó una carpeta enlazada")
		}
	}
	if !exists(precious) || !exists(a.serversDir()) {
		t.Fatal("borró algo fuera de la app")
	}
}

func TestDeleteStopsIfBackupFails(t *testing.T) {
	a, s := newTestServer(t, "26.4.1")
	withWorld(t, s)
	os.WriteFile(filepath.Join(a.dataDir, "backups"), []byte("estorba"), 0o644)
	if _, err := a.Delete(s, true); err == nil || !exists(filepath.Join(s.dir, "world", "level.dat")) || !a.Has(s) {
		t.Error("borró sin poder hacer la copia")
	}
	if s.Snapshot().State != Stopped {
		t.Error("el servidor quedó ocupado")
	}
}
