package binaryrelease

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestRescanPublicAssetsWithoutPreparationArtifacts(t *testing.T) {
	source := fixtureRepo(t)
	dir, m := qualifiedFixture(t)
	m.SourceSHA = source
	for _, p := range []string{"Cargo.toml", "Cargo.lock"} {
		if e := updateVersion(p, "0.1.0", "1.0.0", p == "Cargo.lock"); e != nil {
			t.Fatal(e)
		}
	}
	write(t, "CHANGELOG.md", "## Unreleased\n\n## [1.0.0]\n")
	commit(t, "chore: prepare")
	b, _ := json.Marshal(m)
	if _, e := Git("tag", "-a", "1.0.0", "-m", markerPrefix+string(b)); e != nil {
		t.Fatal(e)
	}
	write(t, "outputs", "")
	t.Setenv("GITHUB_OUTPUT", "outputs")
	corrupt := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/repos/org/repo") {
		case "/releases/latest":
			json.NewEncoder(w).Encode(Release{ID: 1, Tag: "1.0.0"})
		case "/releases/1/assets":
			json.NewEncoder(w).Encode([]Asset{{ID: 1, Name: m.Artifacts[0].Archive}, {ID: 2, Name: m.Artifacts[1].Archive}})
		case "/releases/assets/1", "/releases/assets/2":
			if r.Header.Get("Accept") != "application/octet-stream" {
				t.Error("not an asset download")
			}
			if corrupt {
				fmt.Fprint(w, "modified")
				return
			}
			for _, a := range m.Artifacts {
				if strings.HasSuffix(r.URL.Path, fmt.Sprint(a.ID)) {
					v, _ := os.ReadFile(dir + "/" + a.Arch + "/" + a.Archive)
					w.Write(v)
				}
			}
		default:
			t.Errorf("unexpected endpoint: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a := API{Base: server.URL, Repository: "org/repo", Token: "fixture", Client: server.Client()}
	count := 0
	extract := func(string, string) error { count++; return nil }
	if e := a.readPublished(extract); e != nil || count != 2 {
		t.Fatalf("extract count=%d, %v", count, e)
	}
	os.RemoveAll(".build")
	corrupt = true
	if e := a.readPublished(extract); e == nil || count != 2 {
		t.Fatalf("changed public asset accepted")
	}
}
