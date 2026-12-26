package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tdesaules/github-actions/shared/catalog"
	"github.com/tdesaules/github-actions/shared/publication"
)

// Only the aggregate (after remote index and child verification) can issue
// evidence. Missing advisory files are recorded by omission, never as success.
func qualificationManifest(directory, planPath, root string) error {
	state, err := publication.Load(directory)
	if err != nil {
		return err
	}
	var plan publication.ReleasePlan
	if err = catalog.Read(planPath, &plan); err != nil {
		return err
	}
	if state.Image != "" || state.Version != plan.Version || state.Revision != plan.Base || state.RunID == "" {
		return fmt.Errorf("invalid preparation identity")
	}
	components, err := catalog.Components()
	if err != nil {
		return err
	}
	old, err := catalog.Discover()
	if err != nil {
		return err
	}
	versions := map[string]string{}
	sums := map[string]string{}
	for _, c := range components {
		if c.Image == "" {
			continue
		}
		im := state.Images[c.Image]
		if im == nil || !im.Published {
			return fmt.Errorf("missing published image %s", c.Image)
		}
		version := c.Version
		if change, ok := plan.Components[c.Directory]; ok {
			version = change.Version
		} else if !im.Reused {
			// Mirror the implicit shared-input patch in publication.Finish.
			for _, o := range old {
				if o.Name == c.Image && o.Reference != im.Reference {
					var x, y, z int
					if _, err = fmt.Sscanf(c.Version, "%d.%d.%d", &x, &y, &z); err != nil {
						return err
					}
					version = fmt.Sprintf("%d.%d.%d", x, y, z+1)
				}
			}
		}
		versions[c.Image] = version
		for _, arch := range []string{"amd64", "arm64"} {
			dir := "evidence-" + c.Image + "-" + arch
			for _, name := range []string{"runtime-tests.json", "sbom.spdx.json", "sbom.cdx.json", "security-status.json", "grype.json", "grype-db.json", "review-evidence.json", "qualification.json"} {
				rel := filepath.Join(dir, name)
				sum, err := publication.Checksum(filepath.Join(root, rel))
				if os.IsNotExist(err) && name != "runtime-tests.json" {
					continue
				}
				if err != nil {
					return err
				}
				sums[rel] = sum
			}
		}
	}
	return catalog.Write(filepath.Join(root, "manifest.json"), map[string]any{"schema": 1, "attempt": os.Getenv("GITHUB_RUN_ATTEMPT"), "publication": state, "versions": versions, "sha256": sums})
}
