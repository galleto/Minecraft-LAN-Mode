package sysinfo

import "testing"

func TestServerRAM(t *testing.T) {
	for total, want := range map[int][2]int{2048: {1024, 1024}, 4096: {2560, 1024}, 8192: {6656, 2560}, 32768: {31232, 4096}} {
		if m, r := ServerRAM(total); m != want[0] || r != want[1] {
			t.Errorf("%d: %d %d", total, m, r)
		}
	}
	if MemoryMB() < 512 {
		t.Error("memoria no detectada")
	}
}
