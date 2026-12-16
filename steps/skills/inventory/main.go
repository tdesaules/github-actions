// Enrich Syft's SPDX file inventory with the identity of the qualified skill.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" // SPDX 2.3 packageVerificationCode is defined in terms of SHA-1.
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

type object = map[string]any
type receipt struct {
	Name, Version, Source, SHA256 string
	Tested                        bool
}

var pin = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)==([A-Za-z0-9][A-Za-z0-9._+-]*)$`)
var safeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Syft does not always recognize inline Python script metadata. Never convert
// a version range or environment marker into an invented installed version.
func dependencies(content string) ([]string, error) {
	var block []string
	active := false
	for _, line := range strings.Split(content, "\n") {
		if !active {
			active = line == "# /// script"
			continue
		}
		if line == "# ///" {
			var meta struct {
				Dependencies []string `toml:"dependencies"`
			}
			err := toml.Unmarshal([]byte(strings.Join(block, "\n")), &meta)
			return meta.Dependencies, err
		}
		if !strings.HasPrefix(line, "#") {
			break
		}
		block = append(block, strings.TrimPrefix(strings.TrimPrefix(line, "#"), " "))
	}
	if active {
		return nil, fmt.Errorf("invalid PEP 723 block")
	}
	return nil, nil
}

func inventory(doc object, r receipt, archive []byte) (int, int, error) {
	if !r.Tested || !safeName.MatchString(r.Name) || r.Version == "" || r.Source == "" || fmt.Sprintf("%x", sha256.Sum256(archive)) != r.SHA256 {
		return 0, 0, fmt.Errorf("unqualified or mismatched archive")
	}
	packages, _ := doc["packages"].([]any)
	rels, _ := doc["relationships"].([]any)
	files, _ := doc["files"].([]any)
	var root object
	for _, p := range packages {
		item, _ := p.(object)
		if item["name"] == r.Name && item["versionInfo"] == r.Version && strings.HasPrefix(fmt.Sprint(item["SPDXID"]), "SPDXRef-DocumentRoot-") {
			root = item
		}
	}
	if root == nil {
		return 0, 0, fmt.Errorf("missing named, versioned Syft directory root")
	}
	byName := map[string]object{}
	for _, entry := range files {
		file, _ := entry.(object)
		name, _ := file["fileName"].(string)
		byName[name] = file
	}
	z, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return 0, 0, err
	}
	defer z.Close()
	ar := tar.NewReader(z)
	var checked []any
	var sums []string
	seen := map[string]bool{}
	license := ""
	for {
		h, err := ar.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		prefix := r.Name
		if dir := os.Getenv("COMPOSITE_PATH"); dir != "" {
			if strings.ReplaceAll(dir, "/", "-") != "composites-"+r.Name {
				return 0, 0, fmt.Errorf("wrong composite")
			}
			prefix = dir
		}
		name := strings.TrimPrefix(h.Name, prefix+"/")
		file := byName[name]
		if h.Typeflag != tar.TypeReg || file == nil || name == h.Name {
			return 0, 0, fmt.Errorf("unexpected or unlisted file %s", h.Name)
		}
		delete(byName, name)
		b, err := io.ReadAll(ar)
		if err != nil {
			return 0, 0, err
		}
		sha := fmt.Sprintf("%x", sha256.Sum256(b))
		sha1sum := fmt.Sprintf("%x", sha1.Sum(b))
		values := map[string]string{}
		checks, _ := file["checksums"].([]any)
		for _, v := range checks {
			c, _ := v.(object)
			values[fmt.Sprint(c["algorithm"])] = fmt.Sprint(c["checksumValue"])
		}
		if values["SHA256"] != sha || values["SHA1"] != sha1sum {
			return 0, 0, fmt.Errorf("SBOM checksum mismatch: %s", name)
		}
		sums = append(sums, sha1sum)
		checked = append(checked, file)
		if name == "action.yml" && os.Getenv("COMPOSITE_PATH") != "" {
			license = "NOASSERTION"
		}
		rels = append(rels, object{"spdxElementId": root["SPDXID"], "relationshipType": "CONTAINS", "relatedSpdxElement": file["SPDXID"]})
		if name == "SKILL.md" {
			var meta struct {
				License string `yaml:"license"`
			}
			header, _, ok := bytes.Cut(b, []byte("\n---"))
			if !ok {
				return 0, 0, fmt.Errorf("missing frontmatter terminator")
			}
			if err := yaml.Unmarshal(header, &meta); err != nil {
				return 0, 0, err
			}
			license = meta.License
			if license == "" {
				license = "NOASSERTION"
			}
		}
		if !strings.HasSuffix(name, ".py") {
			continue
		}
		deps, err := dependencies(string(b))
		if err != nil {
			return 0, 0, err
		}
		for _, dep := range deps {
			m := pin.FindStringSubmatch(dep)
			if m == nil {
				return 0, 0, fmt.Errorf("unresolved script dependency %q", dep)
			}
			pkg := strings.ToLower(regexp.MustCompile(`[-_.]+`).ReplaceAllString(m[1], "-"))
			purl := "pkg:pypi/" + pkg + "@" + strings.ReplaceAll(m[2], "+", "%2B")
			if seen[purl] {
				continue
			}
			seen[purl] = true
			id := fmt.Sprintf("SPDXRef-Declared-%x", sha256.Sum256([]byte(purl)))
			packages = append(packages, object{"SPDXID": id, "name": pkg, "versionInfo": m[2], "downloadLocation": "NOASSERTION", "filesAnalyzed": false, "licenseDeclared": "NOASSERTION", "licenseConcluded": "NOASSERTION", "copyrightText": "NOASSERTION", "comment": "Declared by PEP 723 in " + name + "; not bundled", "externalRefs": []object{{"referenceCategory": "PACKAGE-MANAGER", "referenceType": "purl", "referenceLocator": purl}}})
			rels = append(rels, object{"spdxElementId": root["SPDXID"], "relationshipType": "DEPENDS_ON", "relatedSpdxElement": id})
		}
	}
	if license == "" {
		return 0, 0, fmt.Errorf("missing SKILL.md")
	}
	sort.Strings(sums)
	root["filesAnalyzed"] = true
	root["licenseDeclared"] = license
	root["licenseInfoFromFiles"] = []string{"NOASSERTION"}
	root["sourceInfo"] = "Git revision: " + r.Source
	root["checksums"] = []object{{"algorithm": "SHA256", "checksumValue": r.SHA256}}
	root["packageVerificationCode"] = object{"packageVerificationCodeValue": fmt.Sprintf("%x", sha1.Sum([]byte(strings.Join(sums, ""))))}
	doc["files"] = checked
	doc["relationships"] = rels
	doc["packages"] = packages
	return len(checked), len(packages) - 1, nil
}
func write(path string, data object) {
	b, e := json.MarshalIndent(data, "", "  ")
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(path, append(b, '\n'), 0644); e != nil {
		log.Fatal(e)
	}
}
func read(path string, dst any) {
	b, e := os.ReadFile(path)
	if e != nil {
		log.Fatal(e)
	}
	if e = json.Unmarshal(b, dst); e != nil {
		log.Fatal(e)
	}
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-inventory 1")
		return
	}
	var r receipt
	read("packages/receipt.json", &r)
	if !safeName.MatchString(r.Name) || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(r.Version) {
		log.Fatal("invalid identity")
	}
	var doc object
	read("syft.spdx.json", &doc)
	data, e := os.ReadFile("packages/" + r.Name + "-" + r.Version + ".tar.gz")
	if e != nil {
		log.Fatal(e)
	}
	count, deps, e := inventory(doc, r, data)
	if e != nil {
		log.Fatal(e)
	}
	write("sbom.spdx.json", doc)
	text := fmt.Sprintf("### %s %s\n\n%d archived files verified against SPDX, %d dependencies.\n\nArchive SHA-256: `%s`\n", r.Name, r.Version, count, deps, r.SHA256)
	if deps == 0 {
		reason := "No software dependencies identified; file inventory only"
		text += "\nGrype: **not applicable**. " + reason + ".\n"
		write("summary.json", object{"schema_version": 1, "subject": r.SHA256, "advisory": true, "sbom": object{"status": "clean", "outcome": "success", "path": "sbom.spdx.json", "files": count}, "scan": object{"status": "not_applicable", "outcome": "skipped", "reason": reason}})
	}
	fmt.Print(text)
	if p := os.Getenv("GITHUB_STEP_SUMMARY"); p != "" {
		if f, e := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600); e == nil {
			fmt.Fprint(f, text)
			f.Close()
		}
	}
	f, e := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	if _, e = fmt.Fprintf(f, "scan=%t\n", deps > 0); e != nil {
		log.Fatal(e)
	}
}
