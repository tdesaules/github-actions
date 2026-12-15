package binaryrelease

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Only these public artifacts may leave the workspace. Do not glob diagnostics.
var requiredEvidence = map[string]bool{
	"release-evidence.json": true, "release-notes.md": true, "test-report.json": true,
	"test-report.junit.xml": true, "security-report.json": true, "provenance.intoto.jsonl": true,
	"security-reports.tar.gz": false, "sbom.tar.gz": false, "test-reports.tar.gz": false,
}

func evidenceFiles(dir, repo, tag, target string) ([]string, error) {
	var manifest struct {
		Schema          int `json:"schema_version"`
		Repository, Tag string
		Target          string `json:"target_sha"`
		Assets          map[string]string
		Components      []json.RawMessage
	}
	b, e := os.ReadFile(filepath.Join(dir, "release-evidence.json"))
	if e != nil {
		return nil, e
	}
	if json.Unmarshal(b, &manifest) != nil || manifest.Schema != 1 || manifest.Repository != repo || manifest.Tag != tag || manifest.Target != target || !sha.MatchString(target) || len(manifest.Components) == 0 {
		return nil, fmt.Errorf("release evidence identity mismatch")
	}
	for name := range manifest.Assets {
		if _, ok := requiredEvidence[name]; !ok || name == "release-evidence.json" {
			return nil, fmt.Errorf("unexpected asset: %q", name)
		}
	}
	var files []string
	for name, required := range requiredEvidence {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && !required && manifest.Assets[name] == "" {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("missing or invalid asset %s", name)
		}
		sum, err := Hash(path)
		if err != nil || name != "release-evidence.json" && sum != manifest.Assets[name] {
			return nil, fmt.Errorf("checksum mismatch: %s", name)
		}
		files = append(files, path)
	}
	sort.Strings(files)
	var checks strings.Builder
	for _, path := range files {
		name := filepath.Base(path)
		sum := manifest.Assets[name]
		if name == "release-evidence.json" {
			sum, e = Hash(path)
			if e != nil {
				return nil, e
			}
		}
		fmt.Fprintf(&checks, "%s  %s\n", sum, name)
	}
	sums := filepath.Join(dir, "SHA256SUMS")
	data, err := os.ReadFile(sums)
	if err != nil || string(data) != checks.String() {
		return nil, fmt.Errorf("invalid SHA256SUMS")
	}
	files = append(files, sums)
	bundle := sums + ".sigstore.json"
	if st, err := os.Lstat(bundle); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
		files = append(files, bundle)
	}
	return files, nil
}

// PublishEvidence works against the tag's release, including a retry of a
// partially uploaded set. Never replace or delete conflicting assets.
func (a API) PublishEvidence(tag, target, dir string) error {
	files, e := evidenceFiles(dir, a.Repository, tag, target)
	if e != nil {
		return e
	}
	var release Release
	if _, e = a.json("GET", "/releases/tags/"+tag, nil, &release); e != nil {
		return e
	}
	if release.Tag != tag || release.ID == 0 {
		return fmt.Errorf("invalid release identity")
	}
	assets, e := a.assets(release.ID)
	if e != nil {
		return e
	}
	pending := []string{}
	for _, path := range files {
		found := false
		for _, asset := range assets {
			if asset.Name != filepath.Base(path) {
				continue
			}
			if found {
				return fmt.Errorf("duplicate asset %s", asset.Name)
			}
			found = true
			// Keyless bundles have a different timestamp and certificate on rerun.
			// Preserve the original only if the signed checksums are identical.
			if asset.Name == "SHA256SUMS.sigstore.json" {
				matched := false
				for _, other := range assets {
					if other.Name == "SHA256SUMS" && a.verifyAsset(other, filepath.Join(dir, other.Name)) == nil {
						matched = true
					}
				}
				if !matched {
					return fmt.Errorf("signature without matching checksums")
				}
			} else if e = a.verifyAsset(asset, path); e != nil {
				return fmt.Errorf("%s: %w", asset.Name, e)
			}
		}
		if !found {
			pending = append(pending, path)
		}
	}
	for _, path := range pending {
		if e = a.upload(release.ID, path); e != nil {
			return fmt.Errorf("upload %s: %w", filepath.Base(path), e)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	remote, e := a.assets(release.ID)
	if e != nil {
		return e
	}
	for _, path := range pending {
		count := 0
		for _, asset := range remote {
			if asset.Name != filepath.Base(path) {
				continue
			}
			count++
			if e = a.verifyAsset(asset, path); e != nil {
				return e
			}
		}
		if count != 1 {
			return fmt.Errorf("missing or duplicate uploaded asset: %s", path)
		}
	}
	return nil
}

func AttachEvidence(repo, token, tag string) error {
	if os.Getenv("RELEASE_ASSETS") != "true" {
		return nil
	}
	if os.Getenv("GITHUB_EVENT_NAME") != "push" || os.Getenv("GITHUB_REF") != "refs/tags/"+tag || os.Getenv("GITHUB_REPOSITORY") != repo {
		return fmt.Errorf("expected matching release tag push")
	}
	a, e := NewAPI()
	if e != nil {
		return e
	}
	a.Repository, a.Token = repo, token
	return a.PublishEvidence(tag, os.Getenv("GITHUB_SHA"), "release-assets")
}
