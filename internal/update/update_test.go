package update

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

func TestNewer(t *testing.T) {
	order := []string{"v1.2.0", "v1.3.0-beta", "v1.3.0-beta2", "v1.3.0-beta10", "v1.3.0-rc1", "v1.3.0", "v1.3.1", "v1.10.0", "v2.0.0"}
	for i, a := range order {
		for j, b := range order {
			if newer(a, b) != (i > j) {
				t.Errorf("newer(%s, %s) = %v", a, b, !(i > j))
			}
		}
	}
	if newer("v9.9.9", "desarrollo") || newer("prueba", "v1.0.0") {
		t.Error("comparó algo que no es una versión")
	}
}

func TestPick(t *testing.T) {
	var all []remote
	body := `[
	 {"tag_name":"v1.5.0","prerelease":true,"assets":[{"name":"x","digest":"sha256:aa"}]},
	 {"tag_name":"v1.6.0","draft":true,"assets":[{"name":"x","digest":"sha256:aa"}]},
	 {"tag_name":"v1.4.0","body":"Hola\r\n\r\n## Novedades\r\n- **Uno** y [dos](https://a.b)\r\n\r\n## What's new\r\n- One\r\n\r\n## Otra\r\nno","assets":[{"name":"x","digest":"sha256:bb","browser_download_url":"u"}]},
	 {"tag_name":"v1.3.0","body":"## Novedades\n- Tres","assets":[]},
	 {"tag_name":"v1.2.0","body":"## Novedades\n- Viejo","assets":[{"name":"x","digest":"sha256:cc"}]}]`
	if err := json.Unmarshal([]byte(body), &all); err != nil {
		t.Fatal(err)
	}
	get := func(current, name string) *Release { return pick(append([]remote(nil), all...), current, name) }
	r := get("v1.2.0", "x")
	if r == nil || r.Tag != "v1.4.0" || r.file.Hash != "bb" {
		t.Fatalf("%+v", r)
	}
	if got := r.Notes(); got != "v1.4.0\n• Uno y dos\n\nv1.3.0\n• Tres" {
		t.Errorf("%q", got)
	}
	idioma.SetEnglish(true)
	defer idioma.SetEnglish(false)
	if got := r.Notes(); got != "v1.4.0\n• One\n\nv1.3.0\n• Tres" {
		t.Errorf("%q", got)
	}
	if get("v1.4.0", "x") != nil || get("v1.2.0", "otro") != nil {
		t.Error("ofreció una versión que no toca")
	}
}

// Si algo falla a medias, todo vuelve a como estaba.
func TestSwapBack(t *testing.T) {
	dir, from := t.TempDir(), t.TempDir()
	write(t, filepath.Join(dir, "app"), "vieja")
	write(t, filepath.Join(dir, "otro"), "viejo")
	write(t, filepath.Join(from, "app"), "nueva")
	if err := swap(from, dir, []string{"app", "nuevo-no-existe", "otro"}); err == nil {
		t.Fatal("no avisó")
	}
	entries, _ := os.ReadDir(dir)
	if read(t, filepath.Join(dir, "app")) != "vieja" || read(t, filepath.Join(dir, "otro")) != "viejo" || len(entries) != 2 {
		t.Error("no quedó como estaba:", entries)
	}
}

// TestReplaceRunning compila dos versiones de una app de mentira y deja que la primera,
// abierta, se cambie por la segunda y la abra.
func TestReplaceRunning(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("hace falta go")
	}
	asset := assetName(runtime.GOOS, runtime.GOARCH)
	if asset == "" {
		t.Skip("sin versión para este sistema")
	}
	var file []byte
	var hash string
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/file", func(w http.ResponseWriter, _ *http.Request) { w.Write(file) })
	mux.HandleFunc("/api", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{{"tag_name": "v1.0.0-beta2", "assets": []map[string]string{
			{"name": asset, "digest": "sha256:" + hash, "browser_download_url": srv.URL + "/file"}}}})
	})

	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	build := func(tag, out string) {
		t.Helper()
		pkg := "github.com/galleto/CraftEnCasa/internal/"
		ld := "-X " + pkg + "version.Version=" + tag + " -X " + pkg + "update.api=" + srv.URL + "/api"
		if runtime.GOOS == "windows" {
			ld += " -H=windowsgui" // como la de verdad
		}
		c := exec.Command("go", "build", "-ldflags", ld, "-o", out, "./testdata/app")
		c.Env = append(os.Environ(), "CGO_ENABLED=0")
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
	}
	sign := func(b []byte) { s := sha256.Sum256(b); file, hash = b, hex.EncodeToString(s[:]) }

	dir := filepath.Join(tmp, "Mi carpeta ñ")
	exe := filepath.Join(dir, "craftencasa")
	pack := func(app string) []byte { return []byte(read(t, app)) }
	if runtime.GOOS == "windows" {
		exe = filepath.Join(dir, "CraftEnCasa-Windows (1).exe") // el nombre que le deja el navegador
	} else {
		write(t, filepath.Join(dir, "start.sh"), "viejo")
		write(t, filepath.Join(dir, "mio.txt"), "mio")
		pack = func(app string) []byte {
			p := filepath.Join(tmp, "p.tar.gz")
			f, err := os.Create(p)
			if err != nil {
				t.Fatal(err)
			}
			gz := gzip.NewWriter(f)
			tw := tar.NewWriter(gz)
			for name, data := range map[string]string{"craftencasa": read(t, app), "start.sh": "nuevo", "LICENSE": "x"} {
				tw.WriteHeader(&tar.Header{Name: "CraftEnCasa/" + name, Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(data))})
				tw.Write([]byte(data))
			}
			tw.Close()
			gz.Close()
			f.Close()
			return []byte(read(t, p))
		}
	}
	old, fresh := filepath.Join(tmp, "v1.exe"), filepath.Join(tmp, "v2.exe")
	build("v1.0.0-beta", old)
	build("v1.0.0-beta2", fresh)
	write(t, exe, read(t, old))
	log := filepath.Join(tmp, "versiones.txt")

	run := func() (string, error) {
		b, err := exec.Command(exe, log).CombinedOutput()
		return string(b), err
	}
	same := func(why string) {
		t.Helper()
		entries, _ := os.ReadDir(dir)
		if read(t, exe) != read(t, old) || len(entries) > 3 {
			t.Fatalf("%s: la app no quedó como estaba: %v", why, entries)
		}
	}
	// Un archivo cambiado por el camino no se usa.
	sign(pack(fresh))
	hash = strings.Repeat("0", 64)
	if out, err := run(); err == nil {
		t.Fatal("aceptó una descarga alterada", out)
	}
	same("alterada")
	// Uno que no es la version anunciada, tampoco.
	sign(pack(old))
	if out, err := run(); err == nil {
		t.Fatal("aceptó otra versión", out)
	}
	same("otra versión")

	os.Remove(log)
	sign(pack(fresh))
	if out, err := run(); err != nil {
		t.Fatal(err, out)
	}
	for end := time.Now().Add(30 * time.Second); !exists(log+".fin") && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	if got := strings.Fields(read(t, log)); strings.Join(got, " ") != "v1.0.0-beta v1.0.0-beta2" {
		t.Fatal("se abrieron:", got)
	}
	if read(t, exe) != read(t, fresh) || exists(filepath.Join(dir, oldDir)) {
		t.Error("no quedó solo la versión nueva")
	}
	if runtime.GOOS != "windows" && (read(t, filepath.Join(dir, "start.sh")) != "nuevo" || read(t, filepath.Join(dir, "mio.txt")) != "mio") {
		t.Error("no cambió sus archivos, o tocó uno ajeno")
	}
}

func TestRoot(t *testing.T) {
	app := filepath.Join("x", "CraftEnCasa.app")
	if got := root(filepath.Join(app, "Contents", "MacOS", "craftencasa")); got != app {
		t.Error(got)
	}
	if exe := filepath.Join("a", "b", "c", "craftencasa"); root(exe) != exe {
		t.Error(root(exe))
	}
}

// En macOS se cambia el .app entero. Con un "open" de mentira se prueba en cualquier Unix.
func TestReplaceBundle(t *testing.T) {
	if runtime.GOOS == "windows" || assetName(runtime.GOOS, runtime.GOARCH) == "" {
		t.Skip("solo Unix")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("hace falta go")
	}
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var file []byte
	var hash string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file" {
			w.Write(file)
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{{"tag_name": "v2.0.0", "assets": []map[string]string{
			{"name": assetName(runtime.GOOS, runtime.GOARCH), "digest": "sha256:" + hash, "browser_download_url": "http://" + r.Host + "/file"}}}})
	}))
	defer srv.Close()
	inside := filepath.Join("CraftEnCasa.app", "Contents", "MacOS", "craftencasa")
	exe, fresh := filepath.Join(tmp, "Aplicaciones", inside), filepath.Join(tmp, "nueva", "CraftEnCasa", inside)
	for tag, out := range map[string]string{"v1.0.0": exe, "v2.0.0": fresh} {
		pkg := "github.com/galleto/CraftEnCasa/internal/"
		c := exec.Command("go", "build", "-ldflags", "-X "+pkg+"version.Version="+tag+" -X "+pkg+"update.api="+srv.URL+"/api", "-o", out, "./testdata/app")
		c.Env = append(os.Environ(), "CGO_ENABLED=0")
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, b)
		}
	}
	write(t, filepath.Join(filepath.Dir(exe), "..", "de-antes"), "x")
	pack := filepath.Join(tmp, "p.tar.gz")
	if b, err := exec.Command("tar", "-czf", pack, "-C", filepath.Join(tmp, "nueva"), "CraftEnCasa").CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	file = []byte(read(t, pack))
	s := sha256.Sum256(file)
	hash = hex.EncodeToString(s[:])

	write(t, filepath.Join(tmp, "bin", "open"), "#!/bin/sh\nprintf '%s' \"$*\" > '"+filepath.Join(tmp, "abierto")+"'\n")
	c := exec.Command(exe, filepath.Join(tmp, "log"))
	c.Env = append(os.Environ(), "PATH="+filepath.Join(tmp, "bin")+":"+os.Getenv("PATH"))
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	if read(t, exe) != read(t, fresh) || exists(filepath.Join(filepath.Dir(exe), "..", "de-antes")) {
		t.Error("no cambió el .app entero")
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if b, _ := os.ReadFile(filepath.Join(tmp, "abierto")); strings.HasPrefix(string(b), "-n "+filepath.Join(tmp, "Aplicaciones", "CraftEnCasa.app")+" --args") {
			return
		}
	}
	t.Error("no volvió a abrir el .app")
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
