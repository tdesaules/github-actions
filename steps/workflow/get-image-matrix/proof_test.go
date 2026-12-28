package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tdesaules/github-actions/shared/catalog"
)

func TestDevelopmentArchitecturePolicy(t *testing.T) {
	pair := matrix{Include: []job{{Arch: "amd64"}, {Arch: "arm64"}}}
	for _, tc := range []struct {
		mode, ref, enable, path string
		want                    int
	}{
		{"development", "refs/heads/topic", "false", "tool.go", 1},
		{"development", "refs/heads/topic", "", "tool.go", 2},
		{"development", "refs/heads/topic", "true", "tool.go", 2},
		{"development", "refs/heads/topic", "false", "tool_linux_arm64.go", 2},
		{"development", "refs/heads/topic", "false", "aarch64/recipe", 2},
		{"development", "refs/heads/main", "false", "tool.go", 2},
		{"prepare", "refs/heads/main", "false", "tool.go", 2},
		{"release", "refs/tags/1.2.3", "false", "tool.go", 2},
	} {
		got := branchMatrix(pair, tc.mode, tc.ref, tc.enable, []string{tc.path})
		if len(got.Include) != tc.want || got.Include[0].Arch != "amd64" {
			t.Fatal(tc, got)
		}
	}
}

func TestQualificationPair(t *testing.T) {
	for _, scenario := range []string{"valid", "wrong run", "wrong source", "wrong attempt", "wrong tag", "signature", "version", "index", "missing arm64", "tamper", "failed", "empty", "wrong child"} {
		t.Run(scenario, func(t *testing.T) {
			run := cacheRun{ID: 12, Attempt: 2, SHA: strings.Repeat("d", 40)}
			ref := "ghcr.io/tdesaules/github-actions/check-a@sha256:" + strings.Repeat("a", 64)
			c := catalog.Component{Version: "1.2.1", Image: "check-a"}
			p := proofManifest{Schema: 1, Attempt: "2", Versions: map[string]string{c.Image: c.Version}, SHA256: map[string]string{}}
			p.Publication.RunID = "12"
			p.Publication.Revision = run.SHA
			p.Publication.Version = "2.0.0"
			im := proofImage{Reference: ref, Published: true, Platforms: map[string]string{"amd64": "sha256:" + strings.Repeat("b", 64), "arm64": "sha256:" + strings.Repeat("c", 64)}}
			if scenario == "wrong child" {
				im.Platforms["arm64"] = ""
			}
			p.Publication.Images = map[string]proofImage{c.Image: im}
			var buf bytes.Buffer
			w := zip.NewWriter(&buf)
			put := func(path, data string) {
				f, err := w.Create(path)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.Write([]byte(data)); err != nil {
					t.Fatal(err)
				}
			}
			for arch := range im.Platforms {
				key := "evidence-check-a-" + arch + "/runtime-tests.json"
				data := `[{"name":"native","passed":true}]`
				if scenario == "failed" {
					data = `[{"name":"native","passed":false}]`
				}
				if scenario == "empty" {
					data = `[]`
				}
				p.SHA256[key] = fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
				if scenario == "missing arm64" && arch == "arm64" {
					continue
				}
				if scenario == "tamper" {
					data += " "
				}
				put(key, data)
				if arch == "arm64" {
					key = "evidence-check-a-arm64/qualification.json"
					p.SHA256[key] = fmt.Sprintf("%x", sha256.Sum256([]byte("{}")))
					put(key, "{}")
				}
			}
			b, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			put("manifest.json", string(b))
			put("manifest.json.sigstore.json", "fixture")
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]*zip.File{}
			for _, f := range z.File {
				files[f.Name] = f
			}
			tag := "2.0.0"
			switch scenario {
			case "wrong run":
				run.ID++
			case "wrong attempt":
				run.Attempt++
			case "wrong source":
				run.SHA = strings.Repeat("f", 40)
			case "wrong tag":
				tag = "2.0.1"
			case "version":
				c.Version = "1.2.2"
			case "index":
				ref += "0"
			}
			verified := false
			proof, err := readProof(t.TempDir(), files, run, tag, func(string) error {
				verified = true
				if scenario == "signature" {
					return fmt.Errorf("invalid signature")
				}
				return nil
			})
			root := t.TempDir()
			if err == nil {
				err = proof.restore(files, root, c, ref)
			}
			if !verified || (err == nil) != (scenario == "valid") {
				t.Fatal(scenario, err)
			}
			if err == nil {
				for _, arch := range []string{"amd64", "arm64"} {
					for _, name := range []string{"runtime-tests.json", "qualification.json"} {
						path := root + "/evidence-check-a-" + arch + "/" + name
						info, err := os.Stat(path)
						if err != nil {
							t.Fatal(err)
						}
						if info.Mode().Perm() != 0644 {
							t.Fatalf("%s: wrong upload permissions %v", path, info.Mode())
						}
					}
				}
			}
		})
	}
}

func TestPreparationProducer(t *testing.T) {
	source := strings.Repeat("e", 40)
	for _, scenario := range []string{"valid", "fork", "branch", "event", "failed", "stale attempt"} {
		t.Run(scenario, func(t *testing.T) {
			r := cacheRun{ID: 123, SHA: source, Attempt: 2, Branch: "main", Event: "workflow_dispatch", Path: issuerWorkflow, Status: "completed"}
			r.HeadRepository.FullName = catalogRepo
			conclusion := "success"
			switch scenario {
			case "fork":
				r.HeadRepository.FullName = "another/repo"
			case "branch":
				r.Branch = "topic"
			case "event":
				r.Event = "push"
			case "failed":
				conclusion = "failure"
			case "stale attempt":
				r.Attempt++
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				if strings.HasSuffix(q.URL.Path, "/runs") {
					json.NewEncoder(w).Encode(map[string]any{"workflow_runs": []any{struct {
						cacheRun
						Conclusion string
					}{r, conclusion}}})
					return
				}
				fmt.Fprintf(w, `{"artifacts":[{"id":22,"name":"qualification-123-2","workflow_run":{"id":123,"head_sha":"%s"}}]}`, source)
			}))
			defer server.Close()
			c := buildCache{client: server.Client(), endpoint: server.URL, repository: catalogRepo, token: "fixture"}
			_, _, err := c.preparation(source)
			if (err == nil) != (scenario == "valid") {
				t.Fatal(err)
			}
		})
	}
}
