package logline

import "testing"

func TestBedrockLine(t *testing.T) {
	if l := Parse("[2026-12-30 14:15:16:987 INFO] §2Hola"); l != (Line{Hour: "14:15:16", Text: "Hola"}) {
		t.Errorf("%+v", l)
	}
	if l := Parse("[2026-12-30 14:15:17:842 ERROR] No targets"); l.Level != Error {
		t.Errorf("%+v", l)
	}
}
