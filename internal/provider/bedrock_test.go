package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBedrockPlugins(t *testing.T) {
	via := `[{"version_type":"beta","game_versions":["2.0","1.21","1.21.4"],"files":[{"url":"beta","primary":true,"hashes":{"sha512":"b"}}]},
		{"version_type":"release","game_versions":["2.0","1.21.4"],"files":[{"url":"otro"},{"url":"estable","primary":true,"hashes":{"sha512":"a"}}]},
		{"version_type":"release","game_versions":["1.21","1.20"],"files":[{"url":"vieja","primary":true}]}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/via" {
			fmt.Fprint(w, via)
			return
		}
		fmt.Fprint(w, `{"downloads":{"spigot":{"name":"x.jar","sha256":"abc"},"fabric":{"sha256":"no"}}}`)
	}))
	defer srv.Close()
	oldG, oldV := geyserURL, viaURL
	manifestCache.Lock()
	oldM, oldAt := manifestCache.versions, manifestCache.at
	manifestCache.versions, manifestCache.at = []manifestVersion{{ID: "2.1-rc-1", Type: "snapshot"}, {ID: "2.0", Type: "release"}, {ID: "1.21.4", Type: "release"}}, time.Now()
	manifestCache.Unlock()
	geyserURL, viaURL = srv.URL+"/", srv.URL+"/via"
	defer func() {
		geyserURL, viaURL = oldG, oldV
		manifestCache.Lock()
		manifestCache.versions, manifestCache.at = oldM, oldAt
		manifestCache.Unlock()
	}()
	for version, want := range map[string]string{"1.21.4": "estable", "1.21": "beta"} {
		p, err := BedrockPlugins(context.Background(), version)
		if err != nil || len(p) != 3 || p[0].Hash != "abc" || p[2].URL != want || p[2].Optional {
			t.Errorf("%s: %v %+v", version, err, p)
		}
	}
	if p, err := BedrockPlugins(context.Background(), "2.0"); err != nil || len(p) != 3 || !p[2].Optional {
		t.Errorf("la última no necesita ViaVersion: %v %+v", err, p)
	}
	if _, err := BedrockPlugins(context.Background(), "1.20"); err == nil {
		t.Error("sin ViaVersion debe avisar")
	}
}
