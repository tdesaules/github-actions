package main

import (
	"fmt"
	"go.yaml.in/yaml/v3"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type job struct {
	Needs []string `yaml:"needs"`
	If    string   `yaml:"if"`
	Steps []struct {
		Uses, Run string
		With      map[string]string
	}
}

func validate(data []byte, names []string) error {
	var w struct{ Jobs map[string]job }
	if e := yaml.Unmarshal(data, &w); e != nil {
		return e
	}
	expected := map[string]bool{"check": true, "lint": true, "release": true, "publish": true}
	for _, n := range names {
		if expected[n] || !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(n) {
			return fmt.Errorf("reserved job %s", n)
		}
		expected[n] = true
	}
	for n, j := range w.Jobs {
		if !expected[n] || len(j.Steps) != 1 || j.Steps[0].Run != "" || !regexp.MustCompile(`^tdesaules/github-actions/composites/[a-z0-9/-]+@([a-f0-9]{40}|[a-f0-9]{64})$`).MatchString(j.Steps[0].Uses) {
			return fmt.Errorf("unexpected job or composite: %s", n)
		}
	}
	for n := range expected {
		if _, ok := w.Jobs[n]; !ok {
			return fmt.Errorf("missing job: %s", n)
		}
	}
	for _, n := range names {
		j := w.Jobs[n]
		s := j.Steps[0]
		if s.With["source"] != "${{ fromJSON(needs.check.outputs.sources)['"+n+"'] }}" || s.With["version"] != "${{ fromJSON(needs.check.outputs.versions)['"+n+"'] }}" {
			return fmt.Errorf("miswired source/version for %s", n)
		}
		if !strings.Contains(s.Uses, "/composites/skills/qualify@") || s.With["name"] != n || !strings.Contains(j.If, "['"+n+"']") {
			return fmt.Errorf("wrong qualification for %s", n)
		}
		for _, down := range []string{"publish", "release"} {
			found := false
			for _, dep := range w.Jobs[down].Needs {
				if dep == n {
					found = true
				}
			}
			if !found || !strings.Contains(w.Jobs[down].If, "needs['"+n+"'].result") {
				return fmt.Errorf("%s missing gate for %s", down, n)
			}
		}
	}
	return nil
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("workflow-components 1")
		return
	}
	data, e := os.ReadFile(".github/workflows/development.yaml")
	if e != nil {
		log.Fatal(e)
	}
	paths, _ := filepath.Glob("*/SKILL.md")
	var names []string
	for _, p := range paths {
		names = append(names, filepath.Dir(p))
	}
	if e = validate(data, names); e != nil {
		log.Fatal(e)
	}
}
