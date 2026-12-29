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

	"github.com/tdesaules/github-actions/shared/agentic"
	"github.com/tdesaules/github-actions/shared/atomicrelease"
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
	Previous      string `json:"previous,omitempty"`
	Distribution  string `json:"distribution,omitempty"`
	Source        string `json:"source,omitempty"`
	Archive       string `json:"archive_sha256,omitempty"`
	Reused        bool   `json:"reused"`
	dir, security string
	atomicChecks  []string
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
		Components        []struct{ Name, Image, Version, Directory string }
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
	if len(inventory.Components) > 0 {
		versions := map[string]string{}
		dirs := map[string]string{}
		for _, c := range inventory.Components {
			if !nameRE.MatchString(c.Name) || !versionRE.MatchString(c.Version) {
				return nil, fmt.Errorf("invalid component %s", c.Name)
			}
			if c.Image != "" {
				versions[c.Image] = c.Version
				dirs[c.Image] = c.Directory
				continue
			}
			dirs["composite-"+c.Name] = c.Directory
			var receipt struct {
				Name, Directory, Version, Source, Reference string
				SHA                                         string `json:"archive_sha256"`
			}
			path := "published/published-composite-" + c.Name + "/composite-publication.json"
			if err := read(path, &receipt); err != nil {
				return nil, err
			}
			_, digest, _ := strings.Cut(receipt.Reference, "@")
			if receipt.Name != c.Name || receipt.Directory != c.Directory || receipt.Version != c.Version || !shaRE.MatchString(receipt.Source) || !digestRE.MatchString(digest) || receipt.Reference != "ghcr.io/"+strings.ToLower(os.Getenv("GITHUB_REPOSITORY"))+"/"+c.Directory+"@"+digest {
				return nil, fmt.Errorf("wrong publication for %s", c.Name)
			}
			dir := "qualified/qualified-" + c.Name
			var q struct {
				Name, Version, Source, SHA256 string
				Tested                        bool
			}
			if err := read(dir+"/receipt.json", &q); err != nil {
				return nil, err
			}
			sum, e := hash(dir + "/" + c.Name + "-" + c.Version + ".tar.gz")
			if e != nil || !q.Tested || q.Name != c.Name || q.Version != c.Version || q.Source != receipt.Source || sum != q.SHA256 || sum != receipt.SHA {
				return nil, fmt.Errorf("invalid composite receipt: %s", c.Name)
			}
			result = append(result, subject{Name: "composite-" + c.Name, Version: c.Version, Source: receipt.Source, Reference: receipt.Reference, Digest: digest, Archive: sum, dir: dir, security: "security/security-" + c.Name})
		}
		for i, s := range result {
			if s.Platform != "" {
				result[i].Version = versions[s.Name]
				_, index, _ := strings.Cut(s.Reference, "@")
				result[i].Distribution = "ghcr.io/" + strings.ToLower(os.Getenv("GITHUB_REPOSITORY")) + "/" + dirs[s.Name] + "@" + index
				if result[i].Version == "" {
					return nil, fmt.Errorf("missing step version for %s", s.Name)
				}
			}
			b, e := exec.Command("git", "show", "HEAD^:"+dirs[s.Name]+"/CHANGELOG.md").Output()
			if e != nil {
				return nil, e
			}
			if m := regexp.MustCompile(`(?m)^## ([0-9]+\.[0-9]+\.[0-9]+) - `).FindSubmatch(b); m != nil {
				result[i].Previous = string(m[1])
			}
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
	if s.dir == "source-qualification" {
		return sourceTests(s, t, raw)
	}
	if len(s.atomicChecks) > 0 {
		raw["atomic-publication.json"] = ".build/atomic-publication.json"
		for _, name := range s.atomicChecks {
			t.Cases = append(t.Cases, testCase{Class: s.key(), Name: name})
		}
		return nil
	}
	if s.Reused {
		return nil
	}
	if s.Archive != "" {
		raw[s.key()+"/receipt.json"] = s.dir + "/receipt.json"
		t.Cases = append(t.Cases, testCase{Class: s.key(), Name: "qualified archive and receipt"})
		if s.dir != agentic.Directory {
			return nil
		}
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
	if s.Platform != "" && s.Distribution != "" {
		origin := s.dir + "/qualification.json"
		var q struct{ Source, Run, Attempt, Index, Digest, Version string }
		if err := read(origin, &q); !os.IsNotExist(err) {
			if err != nil || !shaRE.MatchString(q.Source) || q.Run == "" || q.Attempt == "" || q.Index != s.Reference || q.Digest != s.Digest || q.Version != s.Version {
				return fmt.Errorf("mismatched restored native qualification: %s", s.key())
			}
			raw[s.key()+"/qualification.json"] = origin
		}
	}
	raw[s.key()+"/runtime-tests.json"] = path
	return nil
}

// The source archive is generated by GitHub. Bind the report to the exact
// tracked paths, modes and blob IDs, not to a particular gzip encoding.
func sourceSubject(component, repo, tag, sha string) (subject, error) {
	list, err := exec.Command("git", "ls-tree", "-rz", "--full-tree", sha).Output()
	if err != nil || len(list) == 0 {
		return subject{}, fmt.Errorf("missing portable source tree")
	}
	return subject{
		Name: component, Reference: "https://github.com/" + repo + "/tree/" + sha,
		Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(list)), Version: tag,
		Source: sha, dir: "source-qualification", security: "security",
	}, nil
}

func sourceTests(s subject, t *suite, raw files) error {
	path := s.dir + "/repository-tests.json"
	var rows []struct {
		Name, Source string
		Passed       bool
		Seconds      float64
	}
	expected := []string{"python3 -B tests/run.py", "python3 -B -m unittest discover -s tests/integration -v"}
	if err := read(path, &rows); err != nil || len(rows) != len(expected) {
		return fmt.Errorf("missing source qualification")
	}
	for i, row := range rows {
		if !row.Passed || row.Source != s.Source || row.Name != expected[i] || row.Seconds < 0 {
			return fmt.Errorf("invalid source qualification: suite %d", i)
		}
		t.Cases = append(t.Cases, testCase{Class: s.Name, Name: row.Name, Seconds: row.Seconds})
	}
	raw[s.Name+"/repository-tests.json"] = path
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
			expected := s.Archive
			if s.dir == "source-qualification" {
				expected = "git:" + s.Source
			}
			if json.Unmarshal(b, &summary) != nil || summary.Subject != expected {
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
	if os.Getenv("REFERENCES") == "" {
		var rows strings.Builder
		rows.WriteString("\n### Components and immutable references\n\n| Component | Previous | Version | Platforms | Reference |\n| --- | --- | --- | --- | --- |\n")
		for _, s := range items {
			if s.Platform == "linux/arm64" || s.Version == "" {
				continue
			}
			platforms := "portable"
			if s.Platform != "" {
				platforms = "amd64, arm64"
			}
			if s.dir == agentic.Directory || (len(s.atomicChecks) > 0 && s.Name == "iso") {
				platforms = "amd64"
			}
			ref := s.Distribution
			if ref == "" {
				ref = s.Reference
			}
			prior := s.Previous
			if prior == "" {
				prior = "new"
			}
			fmt.Fprintf(&rows, "| %s | %s | %s | %s | `%s` |\n", s.Name, prior, s.Version, platforms, ref)
		}
		if len(items) > 0 && items[0].Version != "" {
			notes += rows.String()
		}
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
func atomicSubjects(repo, tag, sha string) ([]subject, error) {
	var e atomicrelease.Evidence
	if err := read(".build/atomic-publication.json", &e); err != nil {
		return nil, err
	}
	if err := atomicrelease.ValidateEvidence(e, tag, repo); err != nil {
		return nil, err
	}
	if err := atomicrelease.ValidateBundle(e.Qualified, sha, tag, os.Getenv("GITHUB_RUN_ID"), os.Getenv("GITHUB_RUN_ATTEMPT")); err != nil {
		return nil, err
	}
	var result []subject
	for _, r := range []atomicrelease.Receipt{e.Qualified.AMD64, e.Qualified.ARM64, e.Qualified.ISO} {
		s := subject{Name: r.Component, Platform: "linux/" + r.Arch, Version: tag, Source: sha, Reference: e.Image, Digest: r.ManifestDigest, Archive: r.SHA256, security: "security/" + r.Arch}
		if r.Component == "iso" {
			s.Reference = e.ISO
			_, s.Digest, _ = strings.Cut(e.ISO, "@")
			s.security = "security/iso"
			s.atomicChecks = []string{"installer-media"}
		} else {
			for name := range r.Checks {
				s.atomicChecks = append(s.atomicChecks, name)
			}
			sort.Strings(s.atomicChecks)
		}
		result = append(result, s)
	}
	return result, nil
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
	atomic := os.Getenv("ATOMIC_PUBLICATION") == "true"
	component := os.Getenv("SOURCE_COMPONENT")
	if component != "" {
		if !nameRE.MatchString(component) || atomic || os.Getenv("AGENTIC_REFERENCE") != "" || os.Getenv("REFERENCES") != "" {
			return fmt.Errorf("invalid portable source inputs")
		}
		item, err := sourceSubject(component, repo, tag, sha)
		if err != nil {
			return err
		}
		items = []subject{item}
	} else if atomic {
		items, e = atomicSubjects(repo, tag, sha)
	} else if ref := os.Getenv("AGENTIC_REFERENCE"); ref != "" {
		r, err := agentic.Verify()
		if err != nil {
			return err
		}
		prefix := "ghcr.io/" + repo + "@"
		digest := strings.TrimPrefix(ref, prefix)
		if !strings.HasPrefix(ref, prefix) || !digestRE.MatchString(digest) || (r.Name == "agentic-runtime" && digest != r.Digest) {
			return fmt.Errorf("invalid agentic release reference")
		}
		items = []subject{{Name: r.Name, Reference: ref, Digest: digest, Version: tag, Source: sha, Platform: "linux/amd64", Archive: r.SHA256, dir: agentic.Directory, security: "security"}}
	} else if os.Getenv("REFERENCES") != "" {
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
	if atomic {
		notes, e = atomicrelease.ReleaseNotes(string(data), tag)
		if e != nil {
			return e
		}
	}
	if notes == "" {
		return fmt.Errorf("missing tag notes")
	}
	if atomic || component != "" || os.Getenv("AGENTIC_REFERENCE") != "" {
		notes += fmt.Sprintf("\n[Qualification](https://github.com/%s/actions/runs/%s) · [Inventory](https://github.com/%s/releases/download/%s/release-evidence.json)\n", repo, os.Getenv("GITHUB_RUN_ID"), repo, tag)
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
