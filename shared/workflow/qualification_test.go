package workflow

import (
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func sourceGraph(name string) ([]byte, error) {
	data, err := os.ReadFile("../../.github/workflows/" + name)
	if os.IsNotExist(err) {
		return os.ReadFile("../../templates/catalog/" + name)
	}
	return data, err
}

func TestEntryWorkflowRouting(t *testing.T) {
	type step struct {
		Uses, If string
		With     map[string]string
	}
	type job struct {
		If          string
		Steps       []step
		Permissions map[string]string
	}
	type document struct {
		On    map[string]any `yaml:"on"`
		Title string         `yaml:"run-name"`
		Jobs  map[string]job
	}
	read := func(path string, value any) {
		t.Helper()
		data, err := os.ReadFile("../../" + path)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(data, value); err != nil {
			t.Fatal(err)
		}
	}
	entry := func(name string) document {
		t.Helper()
		var d document
		read(".github/workflows/"+name+".yaml", &d)
		if d.Title != "(${{ github.ref_type }}/${{ github.ref_name }}): ${{ github.workflow }}" {
			t.Fatalf("%s: unexpected run title", name)
		}
		for id, j := range d.Jobs {
			if len(j.Steps) != 1 || !strings.HasPrefix(j.Steps[0].Uses, "tdesaules/github-actions/composites/catalog/") {
				t.Fatalf("%s/%s: expected one catalog composite", name, id)
			}
		}
		return d
	}
	dev := entry("development")
	push, _ := dev.On["push"].(map[string]any)
	if len(dev.On) != 1 || push["branches"] == nil || push["tags"] == nil {
		t.Fatal("development must own branch and tag pushes only")
	}
	for _, id := range []string{"publish", "release"} {
		if !strings.Contains(dev.Jobs[id].If, "github.ref_type == 'tag'") {
			t.Fatalf("%s must require a tag", id)
		}
	}
	if dev.Jobs["release"].Permissions["contents"] != "write" {
		t.Fatal("release needs contents write")
	}
	release := entry("release")
	if len(release.On) != 1 || release.On["workflow_dispatch"] == nil || !strings.Contains(release.Jobs["release-prepare"].If, "github.ref == 'refs/heads/main'") {
		t.Fatal("manual preparation must be restricted to main")
	}
	maintenance := entry("maintenance")
	if len(maintenance.On) != 2 || maintenance.On["schedule"] == nil || maintenance.On["workflow_dispatch"] == nil || len(maintenance.Jobs) != 1 {
		t.Fatal("maintenance must be independent and manually callable")
	}
	var action struct{ Runs struct{ Steps []step } }
	read("composites/catalog/maintenance/action.yml", &action)
	policy, renovate := false, false
	for _, s := range action.Runs.Steps {
		if strings.Contains(s.Uses, "/steps/workflow/get-image-matrix@") && s.With["event"] == "maintenance" {
			policy = true
		}
		if strings.Contains(s.Uses, "/steps/maintenance/update-dependencies@") {
			renovate = policy && s.With["dry-run"] == "false" && strings.Contains(s.If, "steps.policy.outcome == 'success'")
		}
	}
	if !renovate {
		t.Fatal("maintenance must validate the ref before running Renovate")
	}
}
