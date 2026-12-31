// Package idioma traduce los textos de la app. En el codigo estan en español, que es el idioma
// de fabrica: T los devuelve tal cual, o en ingles si se eligio.
package idioma

import "sync/atomic"

var inEnglish atomic.Bool

func SetEnglish(on bool) { inEnglish.Store(on) }
func English() bool      { return inEnglish.Load() }

// T traduce un texto. Lo que no esta en la tabla sale en español.
func T(s string) string {
	if !English() {
		return s
	}
	if en, ok := english[s]; ok {
		return en
	}
	return s
}

// Error es un error fijo que se traduce al enseñarlo: se crea antes de saber el idioma.
func Error(s string) error { return &fixed{s} }

type fixed struct{ text string }

func (e *fixed) Error() string { return T(e.text) }

// Other es el nombre del idioma al que se puede cambiar, en ese idioma.
func Other() string {
	if English() {
		return "Español"
	}
	return "English"
}
