package provider

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRealPacks mira archivos y modpacks de verdad: LANMODE_PACKS="a.zip,id-de-modrinth".
func TestRealPacks(t *testing.T) {
	list := os.Getenv("LANMODE_PACKS")
	if list == "" {
		t.Skip("modpacks de verdad: LANMODE_PACKS")
	}
	for _, x := range strings.Split(list, ",") {
		t.Run(x, func(t *testing.T) {
			t.Parallel()
			began := time.Now()
			open := ResolvePack
			if strings.Contains(x, "/") {
				open = OpenPack
			}
			p, err := open(context.Background(), x)
			t.Logf("%s | %q %q %s %s cargador %s | faltan %d %v | %v", time.Since(began).Round(time.Millisecond), p.Title, p.Version, p.ServerType, p.Game, p.Loader, len(p.Missing), p.Missing[:min(3, len(p.Missing))], err)
		})
	}
}
