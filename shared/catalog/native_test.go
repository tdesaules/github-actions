package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type nativeStep struct {
	ID, Uses, If, Run string
	With              map[string]string
	Continue          string `yaml:"continue-on-error"`
}

func TestNativeInventoriesShareArchive(t *testing.T) {
	data, err := os.ReadFile("../../workflow/catalog-native/security/action.yml")
	if err != nil {
		t.Fatal(err)
	}
	var action struct{ Runs struct{ Steps []nativeStep } }
	if err := yaml.Unmarshal(data, &action); err != nil {
		t.Fatal(err)
	}
	byID := map[string]nativeStep{}
	for _, step := range action.Runs.Steps {
		byID[step.ID] = step
	}
	spdx, cdx := byID["security-spdx"], byID["security-cdx"]
	if cdx.With["source"] != spdx.With["source"] || !strings.Contains(cdx.With["source"], "rebuild && 'image' || 'scan'") ||
		!strings.HasPrefix(cdx.If, "fromJSON(inputs.row).rebuild ||") || cdx.With["format"] != "cyclonedx-json" ||
		!strings.HasSuffix(cdx.With["output"], "/sbom.cdx.json") || cdx.Continue != "true" {
		t.Fatal("CycloneDX must cover rebuilds and use the exact SPDX input without gating publication")
	}
}

// Follow the local actions as the runner resolves them after checkout. A
// misplaced guard or an assertion in the parent scope silently loses coverage.
func TestNativeQualification(t *testing.T) {
	t.Chdir("../..")
	images, err := Discover()
	if err != nil {
		t.Fatal(err)
	}
	suites := map[string]string{}
	for _, image := range images {
		if _, err := os.Stat(image.Directory + "/tests/action.yml"); err == nil {
			suites["./"+image.Directory+"/tests"] = image.Name
		}
	}
	read := func(path string, target any) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}
	const root = "./workflow/catalog-native"
	seen := map[string]bool{}
	candidates := map[string]bool{}
	negative := map[string]bool{}
	ref := regexp.MustCompile(`steps\.([\w-]+)\.`)
	var visit func(string, map[string]string)
	visit = func(dir string, args map[string]string) {
		if seen[dir] {
			if dir != root+"/protocol" {
				t.Errorf("duplicate native route: %s", dir)
			}
			return
		}
		seen[dir] = true
		var action struct {
			Inputs map[string]struct{ Required bool }
			Runs   struct {
				Using string
				Steps []nativeStep
			}
		}
		read(filepath.Join(dir, "action.yml"), &action)
		if action.Runs.Using != "composite" || len(action.Runs.Steps) == 0 {
			t.Fatalf("%s: expected native composite", dir)
		}
		for k, input := range action.Inputs {
			if input.Required && args[k] == "" {
				t.Errorf("%s: missing %s", dir, k)
			}
		}
		ids := map[string]bool{}
		for _, step := range action.Runs.Steps {
			if step.Run != "" || step.Uses == "" || strings.Contains(step.Uses, "${{") {
				t.Errorf("%s: expected literal uses", dir)
			}
			data, _ := yaml.Marshal(step)
			for _, m := range ref.FindAllStringSubmatch(string(data), -1) {
				if !ids[m[1]] {
					t.Errorf("%s: out-of-scope reference %s", dir, m[1])
				}
			}
			if step.ID != "" {
				ids[step.ID] = true
			}
			switch {
			case strings.HasPrefix(step.Uses, "./.candidate-actions/"):
				candidates[step.Uses] = true
			case strings.HasPrefix(step.Uses, "./steps/"):
				image := suites[step.Uses]
				family := strings.Split(step.Uses, "/")[2]
				if image == "" || dir != root+"/tests/"+family || step.If != "fromJSON(inputs.row).image == '"+image+"'" {
					t.Errorf("%s: wrong route for %s", dir, step.Uses)
				}
				visit(step.Uses, step.With)
			case strings.HasPrefix(step.Uses, root+"/"):
				if dir == root+"/tests" && step.If != "startsWith(fromJSON(inputs.row).directory, 'steps/"+filepath.Base(step.Uses)+"/')" {
					t.Errorf("wrong family guard: %s", step.Uses)
				}
				visit(step.Uses, step.With)
			}
			if step.Uses == "./workflow/test-step-outcomes" {
				for id := range ids {
					if strings.Contains(step.With["expected-failures"], `"`+id+`"`) {
						negative[id] = true
					}
				}
			}
		}
	}
	visit(root, map[string]string{"row": "row", "port": "port", "mode": "mode"})
	for suite := range suites {
		if !seen[suite] {
			t.Errorf("unreachable %s; run uv run scripts/catalog_topology.py native", suite)
		}
	}
	var baseline struct {
		Jobs map[string]struct{ Steps []nativeStep }
	}
	read("templates/catalog/image.yml", &baseline)
	for _, step := range baseline.Jobs["test"].Steps {
		if strings.HasPrefix(step.Uses, "./.candidate-actions/") && !candidates[step.Uses] {
			t.Errorf("missing candidate: %s", step.Uses)
		}
		if step.Continue != "" && step.ID != "" && !strings.HasPrefix(step.ID, "security-") && !negative[step.ID] {
			t.Errorf("missing negative assertion: %s", step.ID)
		}
	}
}
