package binaryrelease

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestPublishEvidence(t *testing.T) {
	dir := t.TempDir()
	target := strings.Repeat("b", 40)
	sums := map[string]string{}
	add := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
			t.Fatal(err)
		}
		sums[name] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	for name, required := range requiredEvidence {
		if required && name != "release-evidence.json" {
			add(name, []byte(name))
		}
	}
	manifest, _ := json.Marshal(map[string]any{"schema_version": 1, "tag": "1.0.0", "repository": "o/r", "target_sha": target, "components": []string{"example"}, "assets": sums})
	add("release-evidence.json", manifest)
	var names []string
	for name := range sums {
		names = append(names, name)
	}
	sort.Strings(names)
	var body strings.Builder
	for _, name := range names {
		fmt.Fprintf(&body, "%s  %s\n", sums[name], name)
	}
	add("SHA256SUMS", []byte(body.String()))
	var assets []Asset
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/releases/tags/1.0.0":
			json.NewEncoder(w).Encode(Release{ID: 1, Tag: "1.0.0"})
		case r.URL.Path != "/repos/o/r/releases/1/assets":
			http.NotFound(w, r)
		case r.Method == "POST":
			data, _ := io.ReadAll(r.Body)
			assets = append(assets, Asset{Name: r.URL.Query().Get("name"), Size: int64(len(data)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))})
			w.WriteHeader(201)
		default:
			json.NewEncoder(w).Encode(assets)
		}
	}))
	defer server.Close()
	api := API{Base: server.URL, Repository: "o/r", Client: server.Client()}
	publish := func() error { return api.PublishEvidence("1.0.0", target, dir) }
	for i := 0; i < 2; i++ {
		if err := publish(); err != nil || len(assets) != len(sums) {
			t.Fatal(err, assets)
		}
	}
	assets[0].Digest = "sha256:" + strings.Repeat("0", 64)
	if publish() == nil {
		t.Fatal("overwrote a conflicting remote asset")
	}
	if _, err := evidenceFiles(dir, "o/r", "1.0.1", target); err == nil {
		t.Fatal("accepted another tag")
	}
	add("test-report.json", []byte("tampered"))
	if _, err := evidenceFiles(dir, "o/r", "1.0.0", target); err == nil {
		t.Fatal("accepted altered local evidence")
	}
}
