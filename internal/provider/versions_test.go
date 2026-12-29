package provider

import (
	"slices"
	"testing"
)

func TestVersionHelpers(t *testing.T) {
	all := []Version{{ID: "26.5-snapshot-1", Snapshot: true}, {ID: "26.4.1", Snapshot: false}, {ID: "26.1", Snapshot: false}, {ID: "1.21.11", Snapshot: false}, {ID: "25w35a", Snapshot: true}, {ID: "1.21", Snapshot: false}, {ID: "1.20.6", Snapshot: false}}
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
