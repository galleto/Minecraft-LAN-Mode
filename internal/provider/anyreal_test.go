package provider

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRealNames busca por nombre y elige servidor: LANMODE_NAMES="Create,Cobblemon+JEI".
func TestRealNames(t *testing.T) {
	list := os.Getenv("LANMODE_NAMES")
	if list == "" {
		t.Skip("mods de verdad: LANMODE_NAMES")
	}
	for _, x := range strings.Split(list, ",") {
		t.Run(x, func(t *testing.T) {
			began := time.Now()
			var ids, names []string
			for _, n := range strings.Split(x, "+") {
				found, err := FindAny(context.Background(), Query{Text: n})
				if err != nil || len(found) == 0 {
					t.Logf("%s: %d resultados %v", n, len(found), err)
					return
				}
				names = append(names, found[0].Title)
				if found[0].Pack {
					t.Logf("%s: es un modpack, %q", n, found[0].Title)
					return
				}
				ids = append(ids, found[0].ID)
			}
			fit, err := FitMods(context.Background(), ids)
			t.Logf("%v -> %+v %v en %s", names, fit, err, time.Since(began).Round(time.Millisecond))
		})
	}
}
