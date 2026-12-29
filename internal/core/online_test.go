//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Un script hace de servidor: responde a save-all y anota lo que recibe.
const fakeServer = `echo '[10:00:00 INFO]: Done (1s)!'
while read l; do
  echo "$l" >> recibido.txt
  case "$l" in
    "save-all flush") [ -e mudo ] || echo '[10:00:01 INFO]: Saved the game';;
    stop) exit 0;;
  esac
done
`

func onlineServer(t *testing.T) *Server {
	t.Helper()
	_, s := newTestServer(t, "1.21")
	java := filepath.Join(t.TempDir(), "java")
	if err := os.WriteFile(java, []byte("#!/bin/sh\n"+fakeServer), 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, s.dir, "world/level.dat", "vivo")
	s.begin("x")
	if err := s.launch(java, DefaultSettings()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.app.Shutdown(5 * time.Second) })
	for range 100 {
		if s.Snapshot().State == Running {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no arrancó")
	return nil
}

func TestBackupOnline(t *testing.T) {
	s := onlineServer(t)
	path, err := s.Backup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Error(err)
	}
	if v := s.Snapshot(); v.State != Running || v.Saving {
		t.Errorf("%+v", v)
	}
	s.Stop()
	wait(t, s)
	if got := get(s.dir, "recibido.txt"); !strings.Contains(got, "save-off\nsave-all flush\nsave-on\nstop") {
		t.Errorf("órdenes: %q", got)
	}
}

func TestStopCancelsOnlineBackup(t *testing.T) {
	s := onlineServer(t)
	put(t, s.dir, "mudo", "")
	done := make(chan error, 1)
	go func() { _, err := s.Backup(); done <- err }()
	for range 100 {
		if s.Snapshot().Saving {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Stop()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "apagó") {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("la copia no se canceló")
	}
	if v := wait(t, s); v.Err != nil {
		t.Error(v.Err)
	}
	if left, _ := s.Backups(); len(left) != 0 {
		t.Errorf("dejó copias: %+v", left)
	}
}
