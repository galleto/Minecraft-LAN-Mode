package core

import (
	"cmp"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Paper con Geyser de verdad: LANMODE_REAL_BEDROCK es la carpeta de datos (puede traer
// ya java/) y LANMODE_VERSION la de Minecraft y LANMODE_TYPE el tipo. Baja cientos de MB. No sustituye probar
// con un celular: solo mira que Geyser atienda y que no pregunte nada fuera de la red.
func TestRealBedrock(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_BEDROCK")
	if data == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_BEDROCK=carpeta")
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(time.Minute)
	set := DefaultSettings()
	set.RAMMB, set.Port, set.WorldType, set.Bedrock = 1024, a.FreePort(), "flat", true
	typ := cmp.Or(os.Getenv("LANMODE_TYPE"), "paper")
	s, err := a.Create(CreateOptions{Settings: set, Provider: typ, Version: os.Getenv("LANMODE_VERSION"), AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	began, answered := time.Now(), false
	for time.Since(began) < 4*time.Minute && s.Snapshot().State != Stopped && !answered {
		time.Sleep(time.Second)
		if p := s.Snapshot().Bedrock; p != 0 && s.Snapshot().State == Running {
			if r, err := http.Get("http://127.0.0.1:" + strconv.Itoa(p) + "/"); err == nil {
				t.Log("Geyser responde", r.Status, "en", p, "a los", time.Since(began).Round(time.Second))
				r.Body.Close()
				answered = true
			}
		}
	}
	time.Sleep(4 * time.Second)
	lines, _ := s.LogSince(0)
	log := strings.Join(lines, "\n")
	if !answered {
		t.Fatalf("Geyser no atiende: %v\n%s", s.Snapshot().Err, log[max(0, len(log)-3000):])
	}
	for _, bad := range []string{"STUN discovery", "warden", "Could not load", "Ambiguous plugin"} {
		if strings.Contains(log, bad) {
			t.Errorf("no debe salir %q", bad)
		}
	}
	for _, l := range lines {
		if strings.Contains(l, "eyser") || strings.Contains(l, "loodgate") || strings.Contains(l, "iaVersion") {
			t.Log(l)
		}
	}
	s.Stop()
	<-s.idle()
	if err := s.Snapshot().Err; err != nil {
		t.Error(err)
	}
}

// Un Vanilla de verdad pasa a Paper con un solo boton.
func TestRealLetBedrockIn(t *testing.T) {
	data := os.Getenv("LANMODE_REAL_BEDROCK")
	if data == "" {
		t.Skip("servidor de verdad: LANMODE_REAL_BEDROCK=carpeta")
	}
	a, _, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.Create(CreateOptions{Settings: DefaultSettings(), Provider: "vanilla", Version: os.Getenv("LANMODE_VERSION"), AcceptEULA: true})
	if err != nil {
		t.Fatal(err)
	}
	put(t, s.dir, "world/level.dat", "x")
	if err := s.LetBedrockIn(); err != nil {
		t.Fatal(err)
	}
	<-s.idle()
	set, _ := s.Settings()
	if v := s.Snapshot(); v.Err != nil || v.Provider != "paper" || !set.Bedrock {
		t.Errorf("%+v", v)
	} else {
		t.Log(v.Message)
	}
}
