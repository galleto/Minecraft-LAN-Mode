package core

import (
	"context"
	"os"
	"testing"
)

// Las pruebas no anuncian nada en la red de quien las ejecuta.
func TestMain(m *testing.M) {
	announce = func(context.Context, string, int) {}
	os.Exit(m.Run())
}
