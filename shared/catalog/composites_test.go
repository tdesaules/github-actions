package catalog

import (
	"go.yaml.in/yaml/v3"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Validate the local interfaces as well as action metadata: a syntactically
// valid `uses` can still omit required inputs or pass an obsolete input name.
func TestCompositeInterfaces(t *testing.T) {
	root := "../.."
	count := 0
	err := filepath.WalkDir(filepath.Join(root, "composites"), func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Name() != "action.yml" {
			return nil
		}
		count++
		var metadata struct {
			Runs struct {
				Using string
				Steps []struct {
					Uses, Run string
					With      map[string]string
				}
			}
		}
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if e = yaml.Unmarshal(data, &metadata); e != nil {
			return e
		}
		if metadata.Runs.Using != "composite" {
			t.Errorf("%s is not a composite", path)
		}
		docker := 0
		for _, step := range metadata.Runs.Steps {
			name, pin, _ := strings.Cut(step.Uses, "@")
			if step.Run != "" || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(pin) {
				t.Errorf("%s: expected pinned uses: %s", path, name)
			}
			switch name {
			case "actions/checkout", "actions/create-github-app-token", "actions/upload-artifact", "actions/download-artifact":
				continue
			}
			internal := strings.HasPrefix(path, filepath.Join(root, "composites/catalog")+"/") &&
				regexp.MustCompile(`^tdesaules/github-actions/workflow/catalog-(native|promote|release-assets)$`).MatchString(name)
			if !internal && !strings.HasPrefix(name, "tdesaules/github-actions/steps/") {
				t.Errorf("unknown action %s", name)
				continue
			}
			data, e = os.ReadFile(filepath.Join(root, strings.TrimPrefix(name, "tdesaules/github-actions/"), "action.yml"))
			if e != nil {
				return e
			}
			var action struct {
				Inputs map[string]struct{ Required bool }
				Runs   struct{ Using string }
			}
			if e = yaml.Unmarshal(data, &action); e != nil {
				return e
			}
			buildah := name == "tdesaules/github-actions/steps/oci/build-image"
			kvm := path == filepath.Join(root, "composites/agentic/build/action.yml") &&
				name == "tdesaules/github-actions/steps/workflow/test-build-artifact/kvm"
			if action.Runs.Using != "docker" && !((internal || buildah || kvm) && action.Runs.Using == "composite") {
				t.Errorf("not a Docker action: %s", name)
			}
			docker++
			for key := range step.With {
				if _, ok := action.Inputs[key]; !ok {
					t.Errorf("%s unknown %s input %s", path, name, key)
				}
			}
			for key, in := range action.Inputs {
				if in.Required && step.With[key] == "" {
					t.Errorf("%s missing %s input %s", path, name, key)
				}
			}
		}
		if docker == 0 {
			t.Errorf("%s: missing Docker step", path)
		}
		return nil
	})
	if err != nil || count == 0 {
		t.Fatalf("composites: %d, error: %v", count, err)
	}
}
