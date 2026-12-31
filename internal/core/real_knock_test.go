package core

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Un servidor de Bedrock de verdad que avisa de quien rechaza en la red de la casa.
// LANMODE_REAL_KNOCK=carpeta, LANMODE_KNOCK=programa que intenta entrar.
func TestRealKnock(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_KNOCK")
	if data == "" {
		t.Skip("solo a mano")
	}
	nameless = time.Second
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(10 * time.Second)
	set := DefaultSettings()
	set.Name, set.Port = "Casa", 19150
	s, err := a.Create(CreateOptions{Settings: set, Provider: "bedrock", Version: "0", AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	if zip := os.Getenv("LANMODE_BDS_ZIP"); zip != "" { // ya descargado, para probar sin internet
		if err := s.installBDS(t.Context(), zip); err != nil {
			t.Fatal(err)
		}
		put(t, s.dir, bedrockMark, "1.26.71.1\n")
	}
	for round := range 2 { // al volver a iniciar no cambia de puerto
		if err := s.Start(); err != nil {
			t.Fatal(err)
		}
		for i := 0; s.Snapshot().State != Running; i++ {
			if lines, _ := s.LogSince(0); os.Getenv("LANMODE_BDS_ZIP") != "" && s.Snapshot().State == Starting && strings.Contains(strings.Join(lines, "\n"), "Waiting for Minecraft services") {
				s.mu.Lock() // sin internet se queda ahi, pero ya atiende
				s.state = Running
				s.mu.Unlock()
				continue
			}
			if v := s.Snapshot(); v.State == Stopped || i > 400 {
				lines, _ := s.LogSince(0)
				t.Fatalf("%v\n%s", v.Err, strings.Join(lines, "\n"))
			}
			time.Sleep(100 * time.Millisecond)
		}
		if set, err := s.Settings(); err != nil || set.Port != 19150 || s.Snapshot().Port != 19150 {
			t.Error("cambió el puerto que ve el usuario", set.Port, err)
		}
		time.Sleep(time.Second)
		for _, how := range []string{"direccion", "wifi"} {
			out, err := exec.Command(os.Getenv("LANMODE_KNOCK"), how).CombinedOutput()
			t.Logf("%d %s: %v\n%s", round, how, err, out)
			time.Sleep(2 * time.Second)
			if k := s.Snapshot().Knocks; len(k) != 1 || k[0].Far {
				t.Errorf("%s: no avisó bien: %+v", how, k)
			}
			s.Forget("")
		}
		if os.Getenv("LANMODE_BDS_ZIP") != "" { // mientras espera internet no obedece
			s.Kill()
		} else {
			s.Stop()
		}
		<-s.idle()
		if v := s.Snapshot(); v.Err != nil {
			t.Error(v.Err)
		}
	}
}
