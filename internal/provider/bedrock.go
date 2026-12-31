package provider

import (
	"context"
	"errors"
	"slices"

	"github.com/galleto/CraftEnCasa/internal/download"
	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// Plugin es un complemento que la app instala y mantiene al dia.
type Plugin struct {
	download.File
	Name string // como empieza el nombre del archivo, en minusculas
	Save string // nombre con el que se guarda

	Optional bool // solo hay que ponerlo al dia si ya esta
}

var (
	geyserURL = "https://download.geysermc.org/v2/projects/"
	viaURL    = "https://api.modrinth.com/v2/project/viaversion/version?loaders=%5B%22paper%22%5D"
)

// BedrockPlugins son los que dejan entrar a jugadores de Bedrock en un servidor Paper:
// Geyser traduce el juego y Floodgate evita que necesiten una cuenta de Java.
func BedrockPlugins(ctx context.Context, version string) ([]Plugin, error) {
	var out []Plugin
	for _, x := range []struct{ id, name, save string }{
		{"geyser", "Geyser", "Geyser-Spigot.jar"},
		{"floodgate", "Floodgate", "floodgate-spigot.jar"},
	} {
		url := geyserURL + x.id + "/versions/latest/builds/latest"
		var b struct {
			Downloads map[string]struct{ SHA256 string }
		}
		if err := download.JSON(ctx, url, &b); err != nil {
			return nil, err
		}
		d, ok := b.Downloads["spigot"]
		if !ok || d.SHA256 == "" {
			return nil, errors.New("GeyserMC no publica " + x.name + idioma.T(" para Paper"))
		}
		out = append(out, Plugin{download.File{URL: url + "/downloads/spigot", Label: x.name, HashAlgo: "sha256", Hash: d.SHA256}, x.id, x.save, false})
	}
	all, err := manifest(ctx)
	if err != nil {
		return nil, err
	}
	latest := ""
	for _, v := range all {
		if v.Type == "release" {
			latest = v.ID
			break
		}
	}
	// Geyser entra como un juego de la ultima version: los servidores anteriores
	// necesitan ViaVersion para aceptarlo.
	via, err := viaVersion(ctx, version, latest)
	if version == latest {
		if err != nil {
			return out, nil
		}
		via.Optional = true
	}
	if err != nil {
		return nil, err
	}
	return append(out, via), nil
}

func viaVersion(ctx context.Context, version, latest string) (Plugin, error) {
	var all []struct {
		Type  string   `json:"version_type"`
		Games []string `json:"game_versions"`
		Files []struct {
			URL     string
			Primary bool
			Hashes  struct{ SHA512 string }
		}
	}
	if err := download.JSON(ctx, viaURL, &all); err != nil {
		return Plugin{}, err
	}
	for _, onlyStable := range []bool{true, false} {
		for _, v := range all { // de la mas reciente a la mas antigua
			if onlyStable && v.Type != "release" || !slices.Contains(v.Games, version) || !slices.Contains(v.Games, latest) {
				continue
			}
			for _, f := range v.Files {
				if f.Primary || len(v.Files) == 1 {
					return Plugin{download.File{URL: f.URL, Label: "ViaVersion", HashAlgo: "sha512", Hash: f.Hashes.SHA512}, "viaversion", "ViaVersion.jar", false}, nil
				}
			}
		}
	}
	return Plugin{}, errors.New(idioma.T("no hay ViaVersion para la ") + version + idioma.T("; cambia a la última versión de Minecraft para que entren los de Bedrock"))
}

// En Fabric y NeoForge, Geyser y Floodgate son mods.
const (
	GeyserMod    = "wKkoqHrH"
	FloodgateMod = "bWrNNfkb"
)

// BedrockMods indica si ese tipo de servidor puede juntar mods y jugadores de Bedrock.
func BedrockMods(serverType string) bool { return serverType == "fabric" || serverType == "neoforge" }

// BedrockModVersion es la version de Minecraft que hay que usar para eso. Solo sirve la
// del Geyser mas reciente: los celulares se actualizan solos y no entran con uno viejo.
func BedrockModVersion(ctx context.Context, serverType string) (string, error) {
	prov, err := Get(serverType)
	if err != nil {
		return "", err
	}
	var all []struct {
		Games []string `json:"game_versions"`
	}
	if err := download.JSON(ctx, modrinthURL+"/project/"+GeyserMod+"/version?include_changelog=false&loaders=%5B%22"+serverType+"%22%5D", &all); err != nil {
		return "", err
	}
	if len(all) == 0 {
		return "", errors.New(idioma.T("Geyser no tiene versión para ") + prov.Name())
	}
	has, err := prov.Versions(ctx, true)
	if err != nil {
		return "", err
	}
	for _, v := range has { // de la mas nueva a la mas antigua
		if slices.Contains(all[0].Games, v.ID) {
			return v.ID, nil
		}
	}
	return "", errors.New(prov.Name() + idioma.T(" todavía no tiene la versión de Minecraft que pide Geyser"))
}
