package core

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// bedrockNeeds: el servidor de Mojang usa piezas de Visual C++ que Windows no trae siempre.
func bedrockNeeds() error {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	for _, f := range []string{"msvcp140.dll", "vcruntime140.dll", "vcruntime140_1.dll"} {
		if _, err := os.Stat(filepath.Join(system, f)); os.IsNotExist(err) {
			return errors.New(idioma.T("a este Windows le falta Microsoft Visual C++, que necesita el servidor de Bedrock. ") +
				idioma.T("Instálalo desde la página de Microsoft, https://aka.ms/vs/17/release/vc_redist.x64.exe, y vuelve a iniciar"))
		}
	}
	return nil
}
