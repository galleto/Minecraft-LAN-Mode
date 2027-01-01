package provider

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/download"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(s))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func read(t *testing.T, files map[string]string) (Pack, error) {
	t.Helper()
	b := makeZip(t, files)
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return readPack(z)
}

func TestReadServerPack(t *testing.T) {
	forgeMod := string(makeZip(t, map[string]string{"META-INF/mods.toml": ""}))
	for name, x := range map[string]struct {
		files map[string]string
		want  string
	}{
		"instalador":      {map[string]string{"mods/a.jar": "", "forge-1.18.2-40.2.21-installer.jar": ""}, "forge 1.18.2 40.2.21"},
		"dentro de otra":  {map[string]string{"Pack v5/mods/a.jar": "", "Pack v5/libraries/net/minecraftforge/forge/1.18.2-40.2.0/x.txt": ""}, "forge 1.18.2 40.2.0"},
		"neoforge":        {map[string]string{"mods/a.jar": "", "run.sh": "java @libraries/net/neoforged/neoforge/21.1.90/unix_args.txt"}, "neoforge 1.21.1 21.1.90"},
		"fabric":          {map[string]string{"mods/a.jar": "", "fabric-server-mc.1.20.1-loader.0.15.11-launcher.1.0.1.jar": ""}, "fabric 1.20.1 0.15.11"},
		"variables":       {map[string]string{"mods/a.jar": "", "variables.txt": "MINECRAFT_VERSION=1.20.1\nMODLOADER=Forge\nMODLOADER_VERSION=47.2.0\n"}, "forge 1.20.1 47.2.0"},
		"script Windows":  {map[string]string{"mods/a.jar": "", "start.bat": "@echo off\r\nset MC_VERSION=1.19.2\r\nset FORGE_VERSION=43.3.0\r\n"}, "forge 1.19.2 43.3.0"},
		"solo neoforge":   {map[string]string{"mods/a.jar": "", "start.sh": "NEOFORGE_VERSION=21.1.122\n"}, "neoforge 1.21.1 21.1.122"},
		"manifest lleno":  {map[string]string{"mods/a.jar": "", "mods/b.jar": "", "manifest.json": `{"name":"X","minecraft":{"version":"1.16.5","modLoaders":[{"id":"forge-36.2.39"}]},"files":[{},{}]}`}, "forge 1.16.5 36.2.39"},
		"solo los mods":   {map[string]string{"mods/jei-1.18.2-9.7.jar": forgeMod, "mods/create-1.18.2-0.5.jar": forgeMod, "mods/otro-3.1.jar": ""}, "forge 1.18.2 "},
		"version de otro": {map[string]string{"mods/a.jar": "", "s.conf.txt": "loader_version=1.0.4\nMC_VERSION=1.20.1\nMODLOADER=forge"}, "forge 1.20.1 "},
	} {
		p, err := read(t, x.files)
		if got := p.ServerType + " " + p.Game + " " + p.Loader; err != nil || got != x.want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if _, err := read(t, map[string]string{"manifest.json": `{"minecraft":{"version":"1.18.2","modLoaders":[{"id":"forge-40.2.0"}]},"files":[{},{},{}]}`, "overrides/mods/x.jar": ""}); !errors.Is(err, ErrClientPack) {
		t.Error("el del cliente no sirve:", err)
	}
	for _, f := range []map[string]string{{"level.dat": ""}, {"mods/leeme.txt": ""}, {"mods/a.jar": "no es zip"}} {
		if p, err := read(t, f); err == nil {
			t.Error(f, p)
		}
	}
}

const checkerList = `[{"displayName":"Falling","pattern":"Falling.jar","destination":"mods"},{"displayName":"Ya esta","pattern":"Esta.jar","destination":"mods"},{"displayName":"Textura","pattern":"t.zip","destination":"resourcepacks"}]`

func TestMissing(t *testing.T) {
	index := `{"game":"minecraft","name":"BMC","versionId":"v1","dependencies":{"minecraft":"1.20.1","forge":"47.4.20"},"files":[{"path":"mods/esta.jar"}]}`
	files := map[string]string{PackIndex: index, "overrides/" + CheckerList: checkerList, "overrides/mods/missingmodschecker-forge-1.jar": ""}
	p, err := read(t, files)
	if err != nil || !slices.Equal(p.Missing, []string{"Falling"}) || p.Loader != "47.4.20" || p.ServerType != "forge" {
		t.Fatalf("%+v %v", p, err)
	}
	// Por internet se mira igual, pero a trozos y sin bajarlo entero.
	files["overrides/relleno.bin"] = strings.Repeat("no se comprime ", 10)
	b := makeZip(t, files)
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		http.ServeContent(w, r, "x.zip", time.Time{}, bytes.NewReader(b))
	}))
	defer srv.Close()
	got := PeekPack(context.Background(), Pack{File: download.File{URL: srv.URL}, ServerType: "forge", Game: "1.20.1"})
	if len(got.Missing) != 1 || got.Loader != "47.4.20" || asked != 1 {
		t.Errorf("%+v, %d peticiones", got, asked)
	}
	whole := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(b) }))
	defer whole.Close()
	if got := PeekPack(context.Background(), Pack{File: download.File{URL: whole.URL}}); got.Missing != nil {
		t.Error("sin trozos no se puede mirar", got)
	}
	delete(files, "overrides/mods/missingmodschecker-forge-1.jar")
	if p, _ := read(t, files); p.Missing != nil {
		t.Error("sin el comprobador no se sabe", p.Missing)
	}
}

func TestNewerBuild(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"47.4.20", "47.4.10", true}, {"47.4.9", "47.4.10", false}, {"40.2.0", "40.3.0", false}, {"47.4.10", "47.4.10", false}, {"14.23.5.2860", "14.23.5.2859", true}} {
		if newerBuild(x.a, x.b) != x.want {
			t.Error(x)
		}
	}
}
