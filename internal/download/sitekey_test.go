package download

import (
	"net/http"
	"testing"
)

func TestKeyStaysHome(t *testing.T) {
	old := siteKey
	defer SetSiteKey(old)
	SetSiteKey("secreta")
	for link, want := range map[string]string{
		"https://api.curseforge.com/v1/mods": "secreta", "https://edge.forgecdn.net/files/1": "secreta",
		"http://api.curseforge.com/v1": "", "https://api.modrinth.com/v2": "", "https://forgecdn.net.malo.example/": "", "https://maloforgecdn.net/": "", "https://api.curseforge.com.malo.example/": "",
	} {
		req, _ := http.NewRequest("GET", link, nil)
		req.Header.Set(keyHeader, "secreta") // como si viniera de una redireccion
		if err := follow(req, nil); err != nil || req.Header.Get(keyHeader) != want {
			t.Errorf("%s: %q", link, req.Header.Get(keyHeader))
		}
	}
	SetSiteKey("")
	req, _ := http.NewRequest("GET", "https://api.curseforge.com/", nil)
	if sign(req); req.Header.Get(keyHeader) != "" {
		t.Error("sin clave no se manda nada")
	}
}
