// Assemble already-qualified results. Never build, scan or publish from this action.
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const output = "release-assets"

var (
	nameRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	shaRE     = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
	digestRE  = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	versionRE = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

type object = map[string]any
type subject struct {
	Name          string `json:"name"`
	Reference     string `json:"reference"`
	Platform      string `json:"platform,omitempty"`
	Digest        string `json:"digest"`
	Version       string `json:"version,omitempty"`
	Source        string `json:"source,omitempty"`
	Archive       string `json:"archive_sha256,omitempty"`
	Reused        bool   `json:"reused"`
	dir, security string
}
type testCase struct {
	Class   string  `json:"component" xml:"classname,attr"`
	Name    string  `json:"name" xml:"name,attr"`
	Seconds float64 `json:"seconds,omitempty" xml:"time,attr,omitempty"`
}
type suite struct {
	XMLName xml.Name   `json:"-" xml:"testsuite"`
	Name    string     `json:"name" xml:"name,attr"`
	Count   int        `json:"tests" xml:"tests,attr"`
	Cases   []testCase `json:"cases" xml:"testcase"`
}
type files map[string]string

func read(path string, dst any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, dst)
}
func hash(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), e
}
func packages() ([]subject, error) {
	var refs, versions, sources map[string]string
	var selected map[string]bool
	for k, p := range map[string]any{"REFERENCES": &refs, "VERSIONS": &versions, "SOURCES": &sources, "COMPONENTS": &selected} {
		if json.Unmarshal([]byte(os.Getenv(k)), p) != nil {
			return nil, fmt.Errorf("invalid %s", k)
		}
	}
	if len(refs) == 0 || len(refs) != len(versions) || len(refs) != len(sources) || len(refs) != len(selected) {
		return nil, fmt.Errorf("incomplete package inventory")
	}
	var result []subject
	for name, ref := range refs {
		active, ok := selected[name]
		_, digest, _ := strings.Cut(ref, "@")
		if !ok || !nameRE.MatchString(name) || !shaRE.MatchString(sources[name]) || !versionRE.MatchString(versions[name]) || !digestRE.MatchString(digest) || !strings.HasSuffix(ref, "/"+name+"@"+digest) {
			return nil, fmt.Errorf("invalid package %s", name)
		}
		s := subject{Name: name, Reference: ref, Digest: digest, Version: versions[name], Source: sources[name], Reused: !active}
		if active {
			s.dir = "qualified/qualified-" + name
			s.security = "security/security-" + name
			var r struct {
				Name, Source, Version, SHA256 string
				Tested                        bool
			}
			if err := read(s.dir+"/receipt.json", &r); err != nil {
				return nil, err
			}
			sum, err := hash(s.dir + "/" + name + "-" + s.Version + ".tar.gz")
			if err != nil || !r.Tested || r.Source != s.Source || r.Version != s.Version || r.Name != name || sum != r.SHA256 {
				return nil, fmt.Errorf("invalid qualification for %s", name)
			}
			s.Archive = sum
		}
		result = append(result, s)
	}
	return result, nil
}
func images(tag, sha string) ([]subject, error) {
	var inventory struct {
		Version, Revision string
		Images            map[string]struct {
			Reference string
			Platforms map[string]string
			Published bool
		}
	}
	if e := read("verified/catalog.json", &inventory); e != nil {
		return nil, e
	}
	if inventory.Version != tag || inventory.Revision != sha || len(inventory.Images) == 0 {
		return nil, fmt.Errorf("wrong catalog revision")
	}
	var result []subject
	for name, image := range inventory.Images {
		_, digest, _ := strings.Cut(image.Reference, "@")
		if !nameRE.MatchString(name) || !image.Published || !digestRE.MatchString(digest) || !strings.HasSuffix(image.Reference, "/"+name+"@"+digest) || len(image.Platforms) != 2 {
			return nil, fmt.Errorf("invalid image: %s", name)
		}
		for _, arch := range []string{"amd64", "arm64"} {
			child := image.Platforms[arch]
			if !digestRE.MatchString(child) {
				return nil, fmt.Errorf("missing platform %s/%s", name, arch)
			}
			d := "reports/evidence-" + name + "-" + arch
			result = append(result, subject{Name: name, Reference: image.Reference, Platform: "linux/" + arch, Digest: child, dir: d, security: d})
		}
	}
	return result, nil
}
func (s subject) key() string {
	if s.Platform == "" {
		return s.Name
	}
	return s.Name + "/" + strings.TrimPrefix(s.Platform, "linux/")
}
func (s subject) tests(t *suite, raw files) error {
	if s.Reused {
		return nil
	}
	if s.Archive != "" {
		raw[s.key()+"/receipt.json"] = s.dir + "/receipt.json"
		t.Cases = append(t.Cases, testCase{Class: s.key(), Name: "qualified archive and receipt"})
		return nil
	}
	path := s.dir + "/runtime-tests.json"
	var cases []struct {
		Name   string
		Passed bool
	}
	if err := read(path, &cases); err != nil {
		return err
	}
	if len(cases) == 0 {
		return fmt.Errorf("empty tests: %s", s.key())
	}
	for _, c := range cases {
		if !c.Passed || c.Name == "" {
			return fmt.Errorf("invalid native result: %s", s.key())
		}
		t.Cases = append(t.Cases, testCase{Class: s.key(), Name: c.Name})
	}
	raw[s.key()+"/runtime-tests.json"] = path
	return nil
}
func (s subject) diagnostics(sboms, security files) object {
	row := object{"subject": s.key(), "digest": s.Digest, "scan": "not_run", "spdx": "not_run", "cyclonedx": "not_run"}
	if s.Reused {
		return row
	}
	row["spdx"], row["cyclonedx"], row["scan"] = "unavailable", "unavailable", "unavailable"
	for _, file := range []string{"sbom.spdx.json", "sbom.cdx.json", "summary.json", "security-status.json", "grype.json", "grype-db.json", "review-evidence.json"} {
		path := s.security + "/" + file
		b, e := os.ReadFile(path)
		if e != nil || !json.Valid(b) {
			continue
		}
		if strings.HasPrefix(file, "sbom.") {
			var doc struct{ SPDXVersion, BomFormat string }
			if json.Unmarshal(b, &doc) != nil {
				continue
			}
			switch {
			case file == "sbom.spdx.json" && strings.HasPrefix(doc.SPDXVersion, "SPDX-"):
				row["spdx"] = "available"
			case file == "sbom.cdx.json" && doc.BomFormat == "CycloneDX":
				row["cyclonedx"] = "available"
			default:
				continue
			}
			sboms[s.key()+"/"+file] = path
			continue
		}
		if file == "summary.json" {
			var summary struct {
				Subject string
				Scan    object
			}
			if json.Unmarshal(b, &summary) != nil || summary.Subject != s.Archive {
				continue
			}
			if status, ok := summary.Scan["status"].(string); ok {
				row["scan"] = status
			}
			if counts, ok := summary.Scan["severity_counts"]; ok {
				row["severity_counts"] = counts
			}
		}
		if file == "security-status.json" {
			var ops []struct{ Operation, Subject, Status, Component, Architecture string }
			if json.Unmarshal(b, &ops) != nil {
				continue
			}
			for _, op := range ops {
				if op.Operation == "security-scan" && op.Subject == s.Reference && op.Component == s.Name && "linux/"+op.Architecture == s.Platform {
					row["scan"] = op.Status
				}
			}
		}
		if file == "grype.json" {
			var grype struct {
				Matches []struct{ Vulnerability struct{ Severity string } }
			}
			if json.Unmarshal(b, &grype) == nil && grype.Matches != nil {
				counts := map[string]int{}
				for _, match := range grype.Matches {
					counts[match.Vulnerability.Severity]++
				}
				row["severity_counts"] = counts
			}
		}
		security[s.key()+"/"+file] = path
	}
	return row
}
func keys[T any](m map[string]T) []string {
	var names []string
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
func archive(dst string, entries files) error {
	f, e := os.Create(dst)
	if e != nil {
		return e
	}
	defer f.Close()
	z := gzip.NewWriter(f)
	tw := tar.NewWriter(z)
	for _, name := range keys(entries) {
		b, e := os.ReadFile(entries[name])
		if e != nil {
			return e
		}
		if e = tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(b))}); e != nil {
			return e
		}
		if _, e = tw.Write(b); e != nil {
			return e
		}
	}
	if e = tw.Close(); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	return f.Sync()
}
func writeJSON(name string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(output+"/"+name, append(b, '\n'), 0644)
}
func render(repo, tag, sha, parent, run, notes string, items []subject) error {
	sort.Slice(items, func(i, j int) bool { return items[i].key() < items[j].key() })
	tests := suite{Name: repo + "@" + tag}
	raw, sboms, security := files{}, files{}, files{}
	if os.Getenv("REFERENCES") != "" {
		var results []struct {
			Name, Source string
			Passed       bool
			Seconds      float64
		}
		if err := read("repository-tests.json", &results); err != nil || len(results) == 0 {
			return fmt.Errorf("missing repository qualification")
		}
		for _, result := range results {
			if !result.Passed || result.Source != sha || result.Name == "" {
				return fmt.Errorf("invalid repository qualification")
			}
			tests.Cases = append(tests.Cases, testCase{Class: "repository", Name: result.Name, Seconds: result.Seconds})
		}
		raw["repository-tests.json"] = "repository-tests.json"
	}
	var reports []object
	var subjects []object
	for _, s := range items {
		if e := s.tests(&tests, raw); e != nil {
			return e
		}
		reports = append(reports, s.diagnostics(sboms, security))
		subjects = append(subjects, object{"name": s.key(), "digest": object{"sha256": strings.TrimPrefix(s.Digest, "sha256:")}})
	}
	tests.Count = len(tests.Cases)
	if err := os.Mkdir(output, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(output+"/release-notes.md", []byte(notes), 0644); err != nil {
		return err
	}
	if err := writeJSON("test-report.json", tests); err != nil {
		return err
	}
	b, e := xml.MarshalIndent(tests, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(output+"/test-report.junit.xml", b, 0644); e != nil {
		return e
	}
	if e = writeJSON("security-report.json", object{"advisory": true, "subjects": reports}); e != nil {
		return e
	}
	for file, entries := range map[string]files{"test-reports.tar.gz": raw, "sbom.tar.gz": sboms, "security-reports.tar.gz": security} {
		if len(entries) == 0 {
			continue
		}
		if e = archive(output+"/"+file, entries); e != nil {
			return e
		}
	}
	identity := object{"schema_version": 1, "repository": repo, "tag": tag, "source_sha": parent, "target_sha": sha, "run": run, "workflow": os.Getenv("GITHUB_WORKFLOW_REF")}
	statement := object{"_type": "https://in-toto.io/Statement/v1", "subject": subjects, "predicateType": "https://github.com/tdesaules/github-actions/release-qualification/v1", "predicate": identity}
	b, e = json.Marshal(statement)
	if e != nil {
		return e
	}
	if e = os.WriteFile(output+"/provenance.intoto.jsonl", append(b, '\n'), 0644); e != nil {
		return e
	}
	sums := files{}
	entries, e := os.ReadDir(output)
	if e != nil {
		return e
	}
	for _, f := range entries {
		sum, e := hash(filepath.Join(output, f.Name()))
		if e != nil {
			return e
		}
		sums[f.Name()] = sum
	}
	identity["components"] = items
	identity["assets"] = sums
	if e = writeJSON("release-evidence.json", identity); e != nil {
		return e
	}
	sums["release-evidence.json"], e = hash(output + "/release-evidence.json")
	if e != nil {
		return e
	}
	var text strings.Builder
	for _, name := range keys(sums) {
		fmt.Fprintf(&text, "%s  %s\n", sums[name], name)
	}
	return os.WriteFile(output+"/SHA256SUMS", []byte(text.String()), 0644)
}
func run() error {
	repo, tag, sha := os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_REF_NAME"), os.Getenv("GITHUB_SHA")
	if repo == "" || !versionRE.MatchString(tag) || !shaRE.MatchString(sha) || os.Getenv("GITHUB_REF") != "refs/tags/"+tag || os.Getenv("GITHUB_EVENT_NAME") != "push" {
		return fmt.Errorf("expected tag push")
	}
	revisions, e := exec.Command("git", "rev-parse", "HEAD", "refs/tags/"+tag+"^{commit}", "HEAD^").Output()
	ids := strings.Fields(string(revisions))
	if e != nil || len(ids) != 3 || ids[0] != sha || ids[1] != sha {
		return fmt.Errorf("tag and checkout differ")
	}
	var items []subject
	if os.Getenv("REFERENCES") != "" {
		items, e = packages()
	} else {
		items, e = images(tag, sha)
	}
	if e != nil {
		return e
	}
	data, e := os.ReadFile("CHANGELOG.md")
	if e != nil {
		return e
	}
	notes := ""
	for _, section := range strings.Split(string(data), "\n## ")[1:] {
		first, _, _ := strings.Cut(section, "\n")
		if first == tag || strings.HasPrefix(first, tag+" - ") {
			notes = "## " + strings.TrimSpace(section) + "\n"
			break
		}
	}
	if notes == "" {
		return fmt.Errorf("missing tag notes")
	}
	return render(repo, tag, sha, ids[2], "https://github.com/"+repo+"/actions/runs/"+os.Getenv("GITHUB_RUN_ID"), notes, items)
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--tool-version" {
		fmt.Println("release-evidence 1")
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
