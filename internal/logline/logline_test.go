package logline

import "testing"

func TestParse(t *testing.T) {
	for raw, want := range map[string]Line{
		"[10:20:30] [Server thread/INFO]: System chat: Ana joined the game": {"10:20:30", "Ana joined the game", Info},
		"[10:20:30] [Server thread/WARN]: ojo":                              {"10:20:30", "ojo", Warn},
		"[10:20:30] [Server thread/ERROR]: mal":                             {"10:20:30", "mal", Error},
		"[10:20:30] [Server thread/INFO]: <Ana> ho\x1b[31mla\x07":           {"10:20:30", "<Ana> hola", Chat},
		"\tat java.lang.Thread":                                             {"", "    at java.lang.Thread", Detail},
	} {
		if got := Parse(raw); got != want {
			t.Errorf("%q: %+v", raw, got)
		}
	}
}
