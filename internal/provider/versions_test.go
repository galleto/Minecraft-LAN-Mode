package provider

import (
	"slices"
	"testing"
)

func TestVersionHelpers(t *testing.T) {
	all := []Version{{"26.5-snapshot-1", true}, {"26.4.1", false}, {"26.1", false}, {"1.21.11", false}, {"25w35a", true}, {"1.21", false}, {"1.20.6", false}}
	if got := Families(all); !slices.Equal(got, []string{"26.x", "1.21", "1.20"}) {
		t.Errorf("familias: %v", got)
	}
	if Latest(all) != "26.4.1" {
		t.Error("la última estable no puede ser un snapshot")
	}
	for _, c := range []struct {
		from, to string
		want     bool
	}{{"26.4.1", "1.21", true}, {"1.21", "26.4.1", false}, {"26.4.1", "26.5-snapshot-1", false}, {"desconocida", "26.4.1", true}} {
		if IsDowngrade(all, c.from, c.to) != c.want {
			t.Errorf("%s -> %s", c.from, c.to)
		}
	}
}
