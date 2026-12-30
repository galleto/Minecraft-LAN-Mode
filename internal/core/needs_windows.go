package core

import (
	"errors"
	"os"
	"path/filepath"
)

// bedrockNeeds: el servidor de Mojang usa piezas de Visual C++ que Windows no trae siempre.
func bedrockNeeds() error {
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	for _, f := range []string{"msvcp140.dll", "vcruntime140.dll", "vcruntime140_1.dll"} {
		if _, err := os.Stat(filepath.Join(system, f)); os.IsNotExist(err) {
			return errors.New("a este Windows le falta Microsoft Visual C++, que necesita el servidor de Bedrock. " +
				"Instálalo desde la página de Microsoft, https://aka.ms/vs/17/release/vc_redist.x64.exe, y vuelve a iniciar")
		}
	}
	return nil
}
