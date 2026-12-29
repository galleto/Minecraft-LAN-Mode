package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetch(t *testing.T) {
	block := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != UserAgent {
			t.Errorf("User-Agent = %q", r.UserAgent())
		}
		w.Write([]byte("hola"))
	})
	mux.HandleFunc("/hang", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		select {
		case <-block:
		case <-r.Context().Done():
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer close(block)
	sum := sha256.Sum256([]byte("hola"))
	good := hex.EncodeToString(sum[:])
	dir := t.TempDir()
	dst := filepath.Join(dir, "a.jar")
	ctx := context.Background()

	if err := Fetch(ctx, File{URL: srv.URL + "/ok", Label: "x", HashAlgo: "sha256", Hash: "00"}, dst, nil); err == nil {
		t.Error("debería rechazar un hash distinto")
	}
	if err := Fetch(ctx, File{URL: srv.URL + "/ok", Label: "x", HashAlgo: "sha256"}, dst, nil); err == nil {
		t.Error("debería rechazar un hash vacío")
	}
	if err := Fetch(ctx, File{URL: srv.URL + "/404", Label: "x"}, dst, nil); err == nil {
		t.Error("debería fallar con 404")
	}
	c, cancel := context.WithCancel(ctx)
	time.AfterFunc(50*time.Millisecond, cancel)
	if err := Fetch(c, File{URL: srv.URL + "/hang", Label: "x"}, dst, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelar: %v", err)
	}
	stallTimeout = 100 * time.Millisecond
	if err := Fetch(ctx, File{URL: srv.URL + "/hang", Label: "x"}, dst, nil); err == nil || errors.Is(err, context.Canceled) && err == context.Canceled {
		t.Errorf("descarga detenida: %v", err)
	}
	stallTimeout = 30 * time.Second
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("quedaron restos: %v", left)
	}
	if err := Fetch(ctx, File{URL: srv.URL + "/ok", Label: "x", HashAlgo: "sha256", Hash: good}, dst, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "hola" {
		t.Errorf("contenido %q", b)
	}
}
