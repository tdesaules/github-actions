package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Component directories, not a second registry, define the public contract.
// Legacy build owners and their steps/ interfaces share one version.
type Component struct {
	Directory string `json:"directory"`
	Owner     string `json:"owner"`
	Name      string `json:"name"`
	Image     string `json:"image,omitempty"`
	Version   string `json:"version"`
}

func (c Component) Scope() string {
	if c.Image != "" {
		return "step-" + c.Name
	}
	return "composite-" + c.Name
}

var heading = regexp.MustCompile(`(?m)^## ((?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)) - \d{4}-\d{2}-\d{2}$`)

func Version(notes string) string {
	if m := heading.FindStringSubmatch(notes); m != nil {
		return m[1]
	}
	return ""
}
func Components() ([]Component, error) {
	images, err := Discover()
	if err != nil {
		return nil, err
	}
	var result []Component
	for _, image := range images {
		rel := strings.TrimPrefix(image.Directory, "steps/")
		result = append(result, Component{Directory: "steps/" + rel, Owner: image.Directory, Name: strings.ReplaceAll(rel, "/", "-"), Image: image.Name})
	}
	for _, pattern := range []string{"composites/*/action.yml", "composites/*/*/action.yml"} {
		paths, _ := filepath.Glob(pattern)
		for _, p := range paths {
			dir := filepath.Dir(p)
			result = append(result, Component{Directory: dir, Owner: dir, Name: strings.ReplaceAll(strings.TrimPrefix(dir, "composites/"), "/", "-")})
		}
	}
	seen := map[string]bool{}
	for i, c := range result {
		if seen[c.Scope()] || !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(c.Name) {
			return nil, fmt.Errorf("duplicate or invalid scope %s", c.Scope())
		}
		seen[c.Scope()] = true
		for _, file := range []string{"action.yml", "README.md", "cliff.toml", "CHANGELOG.md"} {
			path := filepath.Join(c.Directory, file)
			info, e := os.Lstat(path)
			if e != nil || !info.Mode().IsRegular() {
				return nil, fmt.Errorf("missing component file %s", path)
			}
		}
		notes, e := os.ReadFile(c.Directory + "/CHANGELOG.md")
		if e != nil || !strings.HasPrefix(string(notes), "# Changelog\n\n## Unreleased\n") {
			return nil, fmt.Errorf("invalid changelog: %s", c.Directory)
		}
		result[i].Version = Version(string(notes))
	}
	return result, nil
}
