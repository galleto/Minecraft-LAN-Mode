package provider

import "testing"

func TestWorldVersions(t *testing.T) {
	all := []Version{{ID: "26.5-pre-1", Snapshot: true}, {ID: "26.4.1"}, {ID: "1.21.9"}, {ID: "1.21.9-rc1", Snapshot: true}, {ID: "1.20.6"}}
	for name, want := range map[string]string{"1.21.9": "1.21.9", "1.21.9 Release Candidate 1": "1.21.9-rc1", "26.5 Pre-Release 1": "26.5-pre-1", "1.12.2": "", "": ""} {
		if got := Match(all, name); got != want {
			t.Errorf("%q: %q, quería %q", name, got, want)
		}
	}
	if ForWorld(all, "1.12.2") != "26.4.1" {
		t.Error("un mundo muy viejo debe ir a la última estable")
	}
	for _, c := range []struct {
		id, name string
		data     int
		older    bool
	}{{"1.20.6", "1.21.9", 4554, true}, {"26.4.1", "1.21.9", 4554, false}, {"1.21.9", "1.21.9", 4554, false},
		{"1.20.6", "1.12.2", 1343, false}, {"1.20.6", "", 0, false}, {"26.4.1", "27.1", 6000, true}} {
		if got := OlderThanWorld(all, c.id, c.name, c.data); got != c.older {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
