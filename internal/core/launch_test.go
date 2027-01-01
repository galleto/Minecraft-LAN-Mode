//go:build !windows

package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Un script hace de Java para comprobar como se interpreta cada cierre.
func TestExitInterpretation(t *testing.T) {
	const done = "echo '[10:00:00] [Server thread/INFO]: Done (1s)!'\n"
	for name, c := range map[string]struct {
		script string
		stop   bool
		fails  bool
	}{
		"cae al iniciar con codigo 0": {"exit 0\n", false, true},
		"cae jugando con codigo 0":    {done + "echo '[10:00:01] [Server thread/ERROR]: This crash report has been saved to: x'\n", false, true},
		"cae con codigo 1":            {done + "exit 1\n", false, true},
		"stop desde el juego":         {done + "exit 0\n", false, false},
		"stop desde la app":           {done + "while read l; do [ \"$l\" = stop ] && exit 0; done\n", true, false},
		"puerto ocupado al iniciar":   {"echo '[10:00:01] [Server thread/WARN]: **** FAILED TO BIND TO PORT!'\nexit 1\n", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			_, s := newTestServer(t, "1.21")
			java := filepath.Join(t.TempDir(), "java")
			if err := os.WriteFile(java, []byte("#!/bin/sh\n"+c.script), 0o755); err != nil {
				t.Fatal(err)
			}
			for range reviveMost { // aqui no interesa que vuelva solo
				s.falls = append(s.falls, time.Now())
			}
			if _, err := s.begin("x"); err != nil {
				t.Fatal(err)
			}
			if err := s.launch(java, DefaultSettings()); err != nil {
				t.Fatal(err)
			}
			if c.stop {
				if err := s.app.Shutdown(5 * time.Second); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-s.idle():
			case <-time.After(5 * time.Second):
				t.Fatal("no terminó")
			}
			if v := s.Snapshot(); (v.Err != nil) != c.fails || v.State != Stopped {
				t.Errorf("estado %v, error %v", v.State, v.Err)
			}
			if busy := new(PortBusyError); strings.HasPrefix(name, "puerto") && !errors.As(s.Snapshot().Err, &busy) {
				t.Error("no explica que el puerto está ocupado")
			}
		})
	}
}
