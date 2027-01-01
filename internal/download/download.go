// Package download descarga archivos y JSON con progreso, cancelacion y hash.
package download

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
	"github.com/galleto/CraftEnCasa/internal/version"
)

// UserAgent identifica la app; PaperMC exige uno propio con forma de contacto.
var UserAgent = "CraftEnCasa/" + version.Version + " (https://github.com/galleto/CraftEnCasa)"

var client = &http.Client{CheckRedirect: follow, Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
	ForceAttemptHTTP2:     true,
}}

// Una descarga sin recibir datos durante este tiempo se da por caida.
var stallTimeout = 30 * time.Second

// File describe una descarga. Hash vacio significa que la fuente no publica uno.
type File struct {
	URL      string
	Label    string
	HashAlgo string // "md5", "sha1", "sha256", "sha512" o ""
	Hash     string
}

// Progress recibe los bytes descargados; total es -1 si no se conoce.
type Progress func(label string, done, total int64)

// StatusError es una respuesta HTTP distinta de 200.
type StatusError struct {
	Host string
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf(idioma.T("%s respondió %d %s"), e.Host, e.Code, http.StatusText(e.Code))
}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	if strings.HasSuffix(req.URL.Hostname(), ".minecraft.net") {
		// Esa web corta la conexion si el identificador lleva un enlace.
		req.Header.Set("User-Agent", "CraftEnCasa/"+version.Version)
	}
	sign(req)
	r, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf(idioma.T("no se pudo conectar con %s; revisa tu internet (%w)"), req.URL.Host, err)
	}
	if r.StatusCode != http.StatusOK {
		r.Body.Close()
		return nil, &StatusError{req.URL.Host, r.StatusCode}
	}
	return r, nil
}

// JSON descarga una respuesta pequeña y la decodifica en v.
func JSON(ctx context.Context, url string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(v)
}

// Text descarga un texto pequeño.
func Text(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, err := get(ctx, url)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	return string(b), err
}

// Fetch baja a un temporal, comprueba el hash y solo entonces lo pone en dst.
func Fetch(ctx context.Context, f File, dst string, p Progress) error {
	var h hash.Hash
	switch f.HashAlgo {
	case "md5":
		h = md5.New()
	case "sha1":
		h = sha1.New()
	case "sha256":
		h = sha256.New()
	case "sha512":
		h = sha512.New()
	case "":
	default:
		return fmt.Errorf(idioma.T("hash no soportado: %s"), f.HashAlgo)
	}
	if h != nil && f.Hash == "" {
		return fmt.Errorf(idioma.T("la fuente no indicó el hash de %s"), f.Label)
	}

	outer := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stall := time.AfterFunc(stallTimeout, cancel)
	defer stall.Stop()

	r, err := get(ctx, f.URL)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	algo, want := f.HashAlgo, f.Hash
	if sum, err := base64.StdEncoding.DecodeString(r.Header.Get("Content-MD5")); h == nil && err == nil && len(sum) == md5.Size {
		h, algo, want = md5.New(), "md5", hex.EncodeToString(sum) // al menos, que llegue entero
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".*.part")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	defer out.Close()

	w := io.Writer(out)
	if h != nil {
		w = io.MultiWriter(out, h)
	}
	pw := &progressWriter{label: f.Label, total: r.ContentLength, report: p, stall: stall}
	if _, err := io.Copy(io.MultiWriter(w, pw), r.Body); err != nil {
		if outer.Err() != nil {
			return outer.Err()
		}
		return fmt.Errorf(idioma.T("se cortó la descarga de %s: %w"), f.Label, err)
	}
	if r.ContentLength >= 0 && pw.done != r.ContentLength {
		return fmt.Errorf(idioma.T("la descarga de %s llegó incompleta"), f.Label)
	}
	if h != nil && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), want) {
		return fmt.Errorf(idioma.T("la descarga de %s no pasó la verificación (%s); inténtalo otra vez"), f.Label, algo)
	}
	if err := out.Close(); err != nil {
		return err
	}
	if p != nil {
		p(f.Label, pw.done, pw.done)
	}
	if err := os.Chmod(out.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(out.Name(), dst)
}

type progressWriter struct {
	label       string
	done, total int64
	last        time.Time
	report      Progress
	stall       *time.Timer
}

func (w *progressWriter) Write(b []byte) (int, error) {
	w.done += int64(len(b))
	w.stall.Reset(stallTimeout)
	if w.report != nil && time.Since(w.last) >= 150*time.Millisecond {
		w.last = time.Now()
		w.report(w.label, w.done, w.total)
	}
	return len(b), nil
}
