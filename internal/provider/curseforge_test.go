package provider

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCurse(t *testing.T) {
	body := makeZip(t, map[string]string{"mods/a.jar": "", "forge-1.18.2-40.2.21-installer.jar": ""})
	sum := sha1.Sum(body)
	share, link, query := "true", "", ""
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	say := func(path string, f func() string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { query = r.URL.RawQuery; w.Write([]byte(f())) })
	}
	mod := func() string {
		return `{"id":490660,"name":"DeceasedCraft","slug":"deceasedcraft","summary":"Zombis","downloadCount":5000000,"authors":[{"name":"Ana"}],"links":{"websiteUrl":"https://www.curseforge.com/minecraft/modpacks/deceasedcraft"},"allowModDistribution":` + share + `}`
	}
	say("/mods/search", func() string { return `{"data":[` + mod() + `]}` })
	say("/mods/490660", func() string { return `{"data":` + mod() + `}` })
	say("/mods/490660/files", func() string {
		return `{"data":[{"id":9,"displayName":"DeceasedCraft v5.10 beta","releaseType":2,"gameVersions":["1.20.1","Forge"],"serverPackFileId":90},
			{"id":8,"displayName":"sin servidor","releaseType":1,"gameVersions":["1.18.2","Forge"]},
			{"id":7,"displayName":"DeceasedCraft v5.5.5","releaseType":1,"gameVersions":["Forge","1.18.2"],"serverPackFileId":70},
			{"id":6,"displayName":"DeceasedCraft v5.4","releaseType":1,"gameVersions":["Forge","1.18.2"],"serverPackFileId":60}]}`
	})
	say("/mods/490660/files/70", func() string {
		return `{"data":{"id":70,"fileName":"Server.zip","downloadUrl":"` + link + `","hashes":[{"value":"aa","algo":2},{"value":"` + hex.EncodeToString(sum[:]) + `","algo":1}]}}`
	})
	mux.HandleFunc("/Server.zip", func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "x.zip", time.Time{}, bytes.NewReader(body))
	})

	oldURL, oldKey, oldLink := curseURL, curseKey, curseLink
	defer func() { curseURL, curseKey, curseLink = oldURL, oldKey, oldLink }()
	curseURL, curseKey = srv.URL, "clave"
	curseLink = func(u *url.URL) bool { return "http://"+u.Host == srv.URL }
	ctx := context.Background()

	list, err := SearchCurse(ctx, "DeceasedCraft")
	if err != nil || len(list) != 1 || !list[0].Curse || list[0].ID != "490660" || list[0].Author != "Ana" || !strings.Contains(list[0].Page, "/deceasedcraft") || !strings.Contains(query, "searchFilter=DeceasedCraft") {
		t.Fatal(list, err, query)
	}
	link = srv.URL + "/Server.zip"
	// Las versiones de Forge tambien son simuladas: la prueba no depende de internet.
	say("/promos", func() string {
		return `{"promos":{"1.20.1-latest":"47.4.20","1.18.2-latest":"40.3.1","1.18.2-recommended":"40.3.0"}}`
	})
	oldForge := forgeURL
	manifestCache.Lock()
	oldList, oldAt := manifestCache.versions, manifestCache.at
	manifestCache.versions, manifestCache.at = []manifestVersion{{ID: "1.20.1", Type: "release"}, {ID: "1.18.2", Type: "release"}}, time.Now()
	manifestCache.Unlock()
	forgeURL = srv.URL + "/promos"
	defer func() {
		forgeURL = oldForge
		manifestCache.Lock()
		manifestCache.versions, manifestCache.at = oldList, oldAt
		manifestCache.Unlock()
	}()
	{
		p, err := ResolveCurse(ctx, "490660")
		if err != nil || p.ServerType != "forge" || p.Game != "1.18.2" || p.Loader != "40.2.21" || p.Curse != "490660/70" || p.Version != "v5.5.5" || p.HashAlgo != "sha1" {
			t.Errorf("%+v %v", p, err)
		}
	}
	f, err := CurseDownload(ctx, "490660/70", "DeceasedCraft")
	if err != nil || f.URL != link || f.Label != "DeceasedCraft" {
		t.Error(f, err)
	}
	var blocked *BlockedError
	link = ""
	if _, err := CurseDownload(ctx, "490660/70", "DeceasedCraft"); !errors.As(err, &blocked) {
		t.Error("sin enlace es que el autor no deja:", err)
	}
	share = "false"
	if _, err := ResolveCurse(ctx, "490660"); !errors.As(err, &blocked) || !strings.HasSuffix(blocked.Page, "/deceasedcraft") {
		t.Error(err)
	}
	link = "https://malo.example/x.zip"
	if _, err := CurseDownload(ctx, "490660/70", "x"); err == nil || errors.As(err, &blocked) {
		t.Error("de otro sitio no se baja:", err)
	}
	for _, ref := range []string{"", "1", "../x/2", "1/2/3"} {
		if _, err := CurseDownload(ctx, ref, "x"); err == nil {
			t.Error(ref)
		}
	}
}

func TestMatch(t *testing.T) {
	if !(match("Cursed Walking", "cursed walking") > match("Cursed Walking Lite", "cursedwalking") && match("The Cursed Walking", "cursed walking") > match("Otro", "cursed walking")) {
		t.Error("lo que mejor coincide va primero")
	}
	for title, text := range map[string]string{"Just Enough Items (JEI)": "jei", "Better MC [FORGE] - BMC4": "Better MC", "Farmer's Delight": "farmers delight"} {
		if !Exact([]Addon{{Title: title}}, text) {
			t.Error(title)
		}
	}
	if Exact([]Addon{{Title: "DeceasedCraft: Wall Stuff"}}, "DeceasedCraft") {
		t.Error("parecido no es igual")
	}
}
