package download

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

const (
	zipBlock  = 256 << 10
	zipBudget = 48 << 20 // mirar dentro nunca debe costar mas que esto
)

// OpenZip lee un .zip de internet por partes, para mirar dentro sin bajarlo entero.
// Lo que se lee asi no esta verificado: solo sirve para avisar.
func OpenZip(ctx context.Context, url string) (*zip.Reader, error) {
	z := &remoteZip{ctx: ctx, url: url, blocks: map[int64][]byte{}}
	if _, err := z.block(0); err != nil {
		return nil, err
	}
	return zip.NewReader(z, z.size)
}

type remoteZip struct {
	ctx    context.Context
	url    string
	mu     sync.Mutex
	size   int64
	blocks map[int64][]byte
}

func (z *remoteZip) ReadAt(p []byte, off int64) (n int, err error) {
	for n < len(p) {
		if off >= z.size {
			return n, io.EOF
		}
		b, err := z.block(off / zipBlock)
		if err != nil {
			return n, err
		}
		at := off % zipBlock
		if at >= int64(len(b)) {
			return n, io.ErrUnexpectedEOF
		}
		c := copy(p[n:], b[at:])
		n, off = n+c, off+int64(c)
	}
	return n, nil
}

func (z *remoteZip) block(i int64) ([]byte, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if b, ok := z.blocks[i]; ok {
		return b, nil
	}
	if len(z.blocks)*zipBlock >= zipBudget {
		return nil, errors.New(idioma.T("el archivo es demasiado grande para mirarlo"))
	}
	ctx, cancel := context.WithTimeout(z.ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, z.url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", i*zipBlock, (i+1)*zipBlock-1))
	sign(req)
	r, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusPartialContent {
		return nil, &StatusError{req.URL.Host, r.StatusCode}
	}
	var from, to, size int64
	if _, err := fmt.Sscanf(r.Header.Get("Content-Range"), "bytes %d-%d/%d", &from, &to, &size); err != nil || from != i*zipBlock {
		return nil, io.ErrUnexpectedEOF
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, zipBlock))
	if err != nil {
		return nil, err
	}
	z.size, z.blocks[i] = size, b
	return b, nil
}
