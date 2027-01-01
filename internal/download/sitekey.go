package download

import (
	"errors"
	"net/http"
	"strings"
)

// CurseForge pide una clave en cada peticion. Solo se manda a sus servidores.
var (
	siteKey   string
	siteHosts = []string{"api.curseforge.com", ".forgecdn.net"}
)

// SetSiteKey guarda la clave de CurseForge; se llama una vez, al arrancar.
func SetSiteKey(key string) { siteKey = key }

const keyHeader = "x-api-key"

func sign(req *http.Request) {
	req.Header.Del(keyHeader)
	if siteKey == "" || req.URL.Scheme != "https" {
		return
	}
	host := strings.ToLower(req.URL.Hostname())
	for _, h := range siteHosts {
		if host == h || strings.HasPrefix(h, ".") && strings.HasSuffix(host, h) {
			req.Header.Set(keyHeader, siteKey)
		}
	}
}

// follow evita que la clave acabe en otro sitio si la respuesta manda a otra direccion.
func follow(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("demasiadas redirecciones")
	}
	sign(req)
	return nil
}
