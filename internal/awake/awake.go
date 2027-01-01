// Package awake evita que el equipo se suspenda solo mientras hay gente jugando.
package awake

import "sync"

// Hold lo mantiene despierto hasta que se llame a la funcion que devuelve. Si el sistema no
// deja, no pasa nada: se suspendera como siempre. Si la app se cierra de golpe, tambien se suelta.
func Hold() (release func()) { return sync.OnceFunc(hold()) }
