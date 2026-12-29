package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAtomicMediaUsesInstallerSubject(t *testing.T) {
	raw := files{}
	var report suite
	s := subject{Name: "iso", Platform: "linux/amd64", atomicChecks: []string{"installer-media"}}
	if err := s.tests(&report, raw); err != nil || len(report.Cases) != 1 || report.Cases[0].Class != "iso/amd64" || raw["atomic-publication.json"] == "" {
		t.Fatal(report, raw, err)
	}
}

func TestSourceSuiteBinding(t *testing.T) {
	t.Chdir(t.TempDir())
	s := subject{Name: "pi-team", Source: strings.Repeat("a", 40), dir: "source-qualification"}
	if err := os.Mkdir(s.dir, 0755); err != nil {
		t.Fatal(err)
	}
	rows := []object{
		{"name": "python3 -B tests/run.py", "passed": true, "source": s.Source},
		{"name": "python3 -B -m unittest discover -s tests/integration -v", "passed": true, "source": s.Source},
	}
	check := func(want bool) {
		t.Helper()
		body, err := json.Marshal(rows)
		if err != nil || os.WriteFile(s.dir+"/repository-tests.json", body, 0644) != nil {
			t.Fatal("cannot create fixture")
		}
		var report suite
		raw := files{}
		err = s.tests(&report, raw)
		if (err == nil) != want || (want && (len(report.Cases) != 2 || len(raw) != 1)) {
			t.Fatal(err, report, raw)
		}
	}
	check(true)
	rows[1]["source"] = strings.Repeat("b", 40)
	check(false)
	rows[1]["source"], rows[0]["passed"] = s.Source, false
	check(false)
	rows[0]["passed"], rows[1]["name"] = true, rows[0]["name"]
	check(false)
	rows = rows[:1]
	check(false)
}

func TestCatalogEvidence(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, arch := range []string{"amd64", "arm64"} {
		dir := "reports/evidence-example-" + arch
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/runtime-tests.json", []byte(`[{"name":"check <input>","passed":true}]`), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("verified", 0755); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	digest := "sha256:" + strings.Repeat("b", 64)
	state := object{"version": "1.0.0", "revision": sha, "images": object{"example": object{"reference": "ghcr.io/a/b/example@" + digest, "published": true, "platforms": object{"amd64": digest, "arm64": digest}}}}
	data, _ := json.Marshal(state)
	if err := os.WriteFile("verified/catalog.json", data, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := images("1.0.1", sha); err == nil {
		t.Fatal("accepted wrong release")
	}
	items, err := images("1.0.0", sha)
	if err != nil {
		t.Fatal(err)
	}
	if err = render("a/b", "1.0.0", sha, sha, "run", "notes", items); err != nil {
		t.Fatal(err)
	}
	var results suite
	if err = read(output+"/test-report.json", &results); err != nil || results.Count != 2 {
		t.Fatal(err, results)
	}
	body, err := os.ReadFile(output + "/SHA256SUMS")
	if err != nil || strings.Contains(string(body), "SHA256SUMS") || !strings.Contains(string(body), "  release-evidence.json") {
		t.Fatal(err, string(body))
	}
	if err = os.WriteFile(items[0].dir+"/runtime-tests.json", []byte(`[{"name":"bad","passed":false}]`), 0644); err != nil {
		t.Fatal(err)
	}
	if items[0].tests(&suite{}, files{}) == nil {
		t.Fatal("accepted failing qualification")
	}
}

func TestSingleReceiptAndReuse(t *testing.T) {
	t.Chdir(t.TempDir())
	src := strings.Repeat("a", 40)
	digest := "sha256:" + strings.Repeat("b", 64)
	for key, v := range map[string]any{
		"COMPONENTS": object{"a": true, "b": false}, "VERSIONS": object{"a": "1.0.0", "b": "1.0.0"},
		"SOURCES": object{"a": src, "b": src}, "REFERENCES": object{"a": "ghcr.io/x/y/a@" + digest, "b": "ghcr.io/x/y/b@" + digest}} {
		b, _ := json.Marshal(v)
		t.Setenv(key, string(b))
	}
	dir := "qualified/qualified-a"
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := dir + "/a-1.0.0.tar.gz"
	if err := os.WriteFile(path, []byte("archive"), 0644); err != nil {
		t.Fatal(err)
	}
	sum, _ := hash(path)
	b, _ := json.Marshal(object{"name": "a", "version": "1.0.0", "source": src, "sha256": sum, "tested": true})
	if err := os.WriteFile(dir+"/receipt.json", b, 0644); err != nil {
		t.Fatal(err)
	}
	items, err := packages()
	if err != nil || len(items) != 2 {
		t.Fatal(err)
	}
	b, _ = json.Marshal([]object{{"name": "repository tests", "source": src, "passed": true}})
	if err = os.WriteFile("repository-tests.json", b, 0644); err != nil {
		t.Fatal(err)
	}
	if err = render("x/y", "1.0.0", src, src, "run", "notes", items); err != nil {
		t.Fatal(err)
	}
	var tests suite
	if err = read(output+"/test-report.json", &tests); err != nil || tests.Count != 2 {
		t.Fatal("reused package counted as a test")
	}
	if err = os.WriteFile(path, []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = packages(); err == nil {
		t.Fatal("accepted changed archive")
	}
}

func TestRestoredNativeIdentity(t *testing.T) {
	s := subject{Name: "check-a", Platform: "linux/amd64", Distribution: "distribution", Reference: "index", Digest: "child", Version: "1.2.3", dir: t.TempDir()}
	if err := os.WriteFile(s.dir+"/runtime-tests.json", []byte(`[{"name":"native","passed":true}]`), 0600); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]string{"source": strings.Repeat("a", 40), "run": "42", "attempt": "1", "index": "index", "digest": "child", "version": "1.2.3"})
	if err := os.WriteFile(s.dir+"/qualification.json", data, 0600); err != nil {
		t.Fatal(err)
	}
	raw := files{}
	if err := s.tests(&suite{}, raw); err != nil || raw["check-a/amd64/qualification.json"] == "" {
		t.Fatal(err, raw)
	}
	s.Digest = "different"
	if err := s.tests(&suite{}, files{}); err == nil {
		t.Fatal("wrong native digest accepted")
	}
}
