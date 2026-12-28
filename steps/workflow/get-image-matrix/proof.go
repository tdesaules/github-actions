package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tdesaules/github-actions/shared/catalog"
	"github.com/tdesaules/github-actions/shared/workflow"
)

const catalogRepo = "tdesaules/github-actions"
const issuerWorkflow = ".github/workflows/release.yaml"

type proofImage struct {
	Reference string
	Published bool
	Platforms map[string]string
}
type proofManifest struct {
	Schema      int
	Attempt     string
	Publication struct {
		RunID             string `json:"run_id"`
		Version, Revision string
		Images            map[string]proofImage
	}
	Versions, SHA256 map[string]string
}

// A development flag is not an authorization to publish a single architecture.
func branchMatrix(m matrix, mode, ref, enable string, paths []string) matrix {
	if mode != "development" || !strings.HasPrefix(ref, "refs/heads/") || ref == "refs/heads/main" || enable != "false" {
		return m
	}
	for _, path := range paths {
		if strings.Contains(strings.ToLower(path), "arm64") || strings.Contains(strings.ToLower(path), "aarch64") {
			return m
		}
	}
	out := matrix{Include: []job{}}
	for _, j := range m.Include {
		if j.Arch != "arm64" {
			out.Include = append(out.Include, j)
		}
	}
	return out
}

func (c buildCache) preparation(source string) (cacheRun, cacheArtifact, error) {
	var list struct {
		Runs []struct {
			cacheRun
			Conclusion string
		} `json:"workflow_runs"`
	}
	var noRun cacheRun
	var missing cacheArtifact
	if c.repository != catalogRepo || c.token == "" || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(source) {
		return noRun, missing, fmt.Errorf("no trusted preparation context")
	}
	if err := c.get("/actions/workflows/release.yaml/runs?event=workflow_dispatch&branch=main&status=success&head_sha="+source, &list); err != nil {
		return noRun, missing, err
	}
	for _, r := range list.Runs {
		if r.ID < 1 || r.Attempt < 1 || r.HeadRepository.FullName != catalogRepo || r.SHA != source || r.Branch != "main" || r.Path != issuerWorkflow || r.Status != "completed" || r.Conclusion != "success" || r.Event != "workflow_dispatch" {
			continue
		}
		artifacts, err := c.artifacts(r.cacheRun)
		if err != nil {
			return noRun, missing, err
		}
		key := fmt.Sprintf("qualification-%d-%d", r.ID, r.Attempt)
		if a, ok := artifacts[key]; ok {
			return r.cacheRun, a, nil
		}
		break
	}
	return noRun, missing, fmt.Errorf("no current signed preparation artifact")
}

// GitHub returns a short-lived URL. Never send the repository token to storage.
func (c buildCache) downloadProof(id int64, path string) error {
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/repos/%s/actions/artifacts/%d/zip", c.endpoint, c.repository, id), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("artifact lookup failed")
	}
	res.Body.Close()
	u, err := res.Location()
	if res.StatusCode != 302 || err != nil || u.Scheme != "https" || u.User != nil {
		return fmt.Errorf("invalid artifact redirect")
	}
	res, err = c.client.Get(u.String())
	if err != nil {
		return fmt.Errorf("artifact storage unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("artifact download failed")
	}
	return copyBounded(path, res.Body, 1<<30)
}
func copyBounded(path string, r io.Reader, limit int64) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("proof file too large")
	}
	return closeErr
}
func verifyProof(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/cosign", "verify-blob", "--bundle", dir+"/manifest.json.sigstore.json", "--certificate-identity", "https://github.com/"+catalogRepo+"/"+issuerWorkflow+"@refs/heads/main", "--certificate-oidc-issuer", "https://token.actions.githubusercontent.com", dir+"/manifest.json")
	cmd.Env = []string{"HOME=/tmp"}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("preparation signature unavailable or invalid")
	}
	return nil
}
func readProof(dir string, files map[string]*zip.File, r cacheRun, tag string, verify func(string) error) (proofManifest, error) {
	var p proofManifest
	for _, name := range []string{"manifest.json", "manifest.json.sigstore.json"} {
		z := files[name]
		if z == nil {
			return p, fmt.Errorf("incomplete proof")
		}
		f, err := z.Open()
		if err != nil {
			return p, err
		}
		err = copyBounded(filepath.Join(dir, name), f, 4<<20)
		f.Close()
		if err != nil {
			return p, err
		}
	}
	if err := verify(dir); err != nil {
		return p, err
	}
	if err := catalog.Read(filepath.Join(dir, "manifest.json"), &p); err != nil {
		return p, err
	}
	if p.Schema != 1 || p.Attempt != strconv.Itoa(r.Attempt) || p.Publication.RunID != strconv.FormatInt(r.ID, 10) || p.Publication.Revision != r.SHA || p.Publication.Version != tag {
		return p, fmt.Errorf("stale preparation manifest")
	}
	return p, nil
}

// Only restore a complete pair. No archive member controls a destination path.
func (p proofManifest) restore(files map[string]*zip.File, root string, c catalog.Component, ref string) error {
	im := p.Publication.Images[c.Image]
	if !im.Published || im.Reference != ref || !catalog.Pinned.MatchString(ref) || len(im.Platforms) != 2 || c.Version == "" || p.Versions[c.Image] != c.Version {
		return fmt.Errorf("image identity mismatch")
	}
	for _, arch := range []string{"amd64", "arm64"} {
		if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(im.Platforms[arch]) {
			return fmt.Errorf("invalid native digest")
		}
		sub := "evidence-" + c.Image + "-" + arch
		dir := filepath.Join(root, sub)
		if err := os.Mkdir(dir, 0755); err != nil {
			return err
		}
		for _, name := range []string{"runtime-tests.json", "sbom.spdx.json", "sbom.cdx.json", "security-status.json", "grype.json", "grype-db.json", "review-evidence.json", "qualification.json"} {
			key := sub + "/" + name
			sum, ok := p.SHA256[key]
			if !ok && name != "runtime-tests.json" {
				continue
			}
			z := files[key]
			if z == nil {
				return fmt.Errorf("missing signed report")
			}
			f, err := z.Open()
			if err != nil {
				return err
			}
			h := sha256.New()
			path := filepath.Join(dir, name)
			err = copyBounded(path, io.TeeReader(f, h), 256<<20)
			f.Close()
			if err != nil || fmt.Sprintf("%x", h.Sum(nil)) != sum {
				return fmt.Errorf("report integrity failure")
			}
			if name == "runtime-tests.json" {
				var tests []struct {
					Name   string
					Passed bool
				}
				if catalog.Read(path, &tests) != nil || len(tests) == 0 {
					return fmt.Errorf("empty test report")
				}
				for _, t := range tests {
					if !t.Passed || t.Name == "" {
						return fmt.Errorf("unsuccessful qualification")
					}
				}
			}
			// Only verified reports cross from the Docker action to the runner.
			// Keep the downloaded archive and verification inputs private.
			if err := os.Chmod(path, 0644); err != nil {
				return err
			}
		}
		if _, ok := p.SHA256[sub+"/qualification.json"]; !ok {
			if err := catalog.Write(dir+"/qualification.json", map[string]string{"source": p.Publication.Revision, "run": p.Publication.RunID, "attempt": p.Attempt, "digest": im.Platforms[arch], "index": im.Reference, "version": c.Version}); err != nil {
				return err
			}
		}
	}
	return nil
}

func proofBaseline(mode, head, plan, version string, components []component) (string, string, string, error) {
	tag, base := version, head
	if mode == "prepare" {
		var x struct {
			Previous, Base string
			Changed        bool
		}
		if catalog.Read(plan, &x) != nil || !x.Changed || x.Base != head || !semver.MatchString(x.Previous) || strings.ContainsAny(x.Previous, "-+") {
			return "", "", "", fmt.Errorf("no prior release")
		}
		tag = x.Previous
		b, err := workflow.Git("rev-parse", "--verify", "refs/tags/"+tag+"^{commit}")
		if err != nil {
			return "", "", "", err
		}
		base = strings.TrimSpace(b)
		if _, err = workflow.Git("merge-base", "--is-ancestor", base, head); err != nil {
			return "", "", "", err
		}
	}
	typ, err := workflow.Git("cat-file", "-t", "refs/tags/"+tag)
	if err != nil || strings.TrimSpace(typ) != "tag" {
		return "", "", "", fmt.Errorf("expected annotated release tag")
	}
	parent, err := workflow.Git("rev-parse", base+"^")
	source := strings.TrimSpace(parent)
	target, tagErr := workflow.Git("rev-parse", "--verify", "refs/tags/"+tag+"^{commit}")
	if err != nil || tagErr != nil || strings.TrimSpace(target) != base || !releaseMetadataCommit(source, base, components) {
		return "", "", "", fmt.Errorf("unverified release lineage")
	}
	return source, base, tag, nil
}

func reuseProof(m matrix, mode, head, plan, version string, components []component) (map[string]bool, error) {
	source, base, tag, err := proofBaseline(mode, head, plan, version, components)
	if err != nil {
		return nil, err
	}
	cache := buildCache{client: &http.Client{Timeout: 180 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, endpoint: "https://api.github.com", token: os.Getenv("INPUT_TOKEN"), repository: os.Getenv("GITHUB_REPOSITORY")}
	run, artifact, err := cache.preparation(source)
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "qualification-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err = cache.downloadProof(artifact.ID, tmp+"/proof.zip"); err != nil {
		return nil, err
	}
	z, err := zip.OpenReader(tmp + "/proof.zip")
	if err != nil {
		return nil, err
	}
	defer z.Close()
	files := map[string]*zip.File{}
	for _, file := range z.File {
		if files[file.Name] != nil {
			return nil, fmt.Errorf("duplicate proof member")
		}
		files[file.Name] = file
	}
	proof, err := readProof(tmp, files, run, tag, verifyProof)
	if err != nil {
		return nil, err
	}
	products, err := catalog.Components()
	if err != nil {
		return nil, err
	}
	changed := map[string]bool{}
	if mode == "prepare" {
		var delta struct {
			Components map[string]struct{ Version string }
		}
		if e := catalog.Read(plan, &delta); e != nil {
			return nil, e
		}
		for _, c := range products {
			if _, ok := delta.Components[c.Directory]; ok {
				changed[c.Image] = true
			}
		}
		paths, e := workflow.Paths(base, head)
		if e != nil {
			return nil, e
		}
		affected, e := selectImages(components, paths, false, rebuildHistory{before: base, base: base, paths: paths})
		if e != nil {
			return nil, e
		}
		for _, j := range affected.Include {
			changed[j.Image] = true
		}
		for _, path := range paths {
			if strings.HasPrefix(path, "shared/testsuite/") || strings.HasPrefix(path, "workflow/catalog-native/") {
				return nil, fmt.Errorf("shared test contract changed")
			}
		}
	}
	refs := map[string]string{}
	for _, j := range m.Include {
		refs[j.Image] = j.Reference
		if j.Rebuild {
			changed[j.Image] = true
		}
	}
	root := ".build/reused"
	if err = os.MkdirAll(".build", 0755); err != nil {
		return nil, err
	}
	if err = os.Mkdir(root, 0755); err != nil {
		return nil, err
	}
	reused := map[string]bool{}
	for _, c := range products {
		if c.Image == "" || changed[c.Image] || refs[c.Image] == "" || c.Image == "workflow-read-published-binary-release" || c.Image == "check-test-catalog" {
			continue
		}
		if mode == "prepare" {
			same, e := equivalentSources(c.Owner, base, head)
			if e != nil || !same {
				continue
			}
		}
		if err := proof.restore(files, root, c, refs[c.Image]); err != nil {
			for _, arch := range []string{"amd64", "arm64"} {
				os.RemoveAll(filepath.Join(root, "evidence-"+c.Image+"-"+arch))
			}
			continue
		}
		reused[c.Image] = true
	}
	return reused, nil
}
