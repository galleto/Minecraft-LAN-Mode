package core

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/galleto/CraftEnCasa/internal/config"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// preferences es lo que se elige para toda la app, no para un servidor.
type preferences struct {
	Language string `json:"language"`
}

func (a *App) preferencesFile() string { return filepath.Join(a.dataDir, "preferencias.json") }

// loadLanguage pone el idioma guardado. Sin archivo, o si esta dañado, es español.
func (a *App) loadLanguage() {
	var p preferences
	if b, err := os.ReadFile(a.preferencesFile()); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	idioma.SetEnglish(p.Language == "en")
}

// SwitchLanguage pasa de español a ingles o al reves, y lo recuerda para la proxima vez.
func (a *App) SwitchLanguage() error {
	p := preferences{Language: "en"}
	if idioma.English() {
		p.Language = "es"
	}
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := config.WriteAtomic(a.preferencesFile(), append(b, '\n')); err != nil {
		return err
	}
	idioma.SetEnglish(p.Language == "en")
	return nil
}
