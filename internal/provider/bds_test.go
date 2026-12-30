package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBedrockLinks(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }))
	defer srv.Close()
	old := linksURL
	linksURL = srv.URL
	defer func() { linksURL = old }()
	list := func(host string) string {
		return `{"result":{"links":[{"downloadType":"serverBedrockWindows","downloadUrl":"` + host + `/bin-win/bedrock-server-1.26.71.1.zip"},` +
			`{"downloadType":"serverBedrockLinux","downloadUrl":"` + host + `/bin-linux/bedrock-server-1.26.71.1.zip"}]}}`
	}
	p, _ := Get(BedrockID)
	body = list("https://www.minecraft.net")
	v, err := p.Versions(context.Background(), true)
	if err != nil || len(v) != 1 || v[0].ID != "1.26.71.1" {
		t.Fatal(v, err)
	}
	if b, err := p.Resolve(context.Background(), "1.26.71.1"); err != nil || b.Jar.URL == "" {
		t.Error(b, err)
	}
	for _, host := range []string{"http://www.minecraft.net", "https://malo.example", "https://minecraft.net.malo.example"} {
		body = list(host)
		if _, err := p.Versions(context.Background(), true); err == nil {
			t.Error("aceptó", host)
		}
	}
	for _, p := range All() {
		if p.ID() == BedrockID {
			t.Error("no se puede cambiar entre Java y Bedrock")
		}
	}
	if bedrockSystem("darwin", "arm64") == "" || bedrockSystem("linux", "arm64") == "" || bedrockSystem("linux", "amd64")+bedrockSystem("windows", "amd64") != "" {
		t.Error("sistemas")
	}
}
