package main

import (
	"encoding/json"
	"fmt"
	"go.yaml.in/yaml/v3"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	product := os.Getenv("AGENTIC_PRODUCT")
	source := os.Getenv("SOURCE_COMPONENT")
	if source != "" {
		if product != "" || !slices.Equal(names, []string{source}) {
			return fmt.Errorf("expected a single source component")
		}
		delete(expected, "publish") // GitHub provides source archives for the verified tag.
	}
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
	if source != "" {
		for id, deps := range map[string][]string{
			"check": {}, "lint": {"check"}, source: {"check", "lint"}, "release": {"check", "lint", source},
		} {
			j := w.Jobs[id]
			bundle := id
			if id == source {
				bundle = "qualify-source"
			}
			if !strings.HasPrefix(j.Steps[0].Uses, "tdesaules/github-actions/composites/"+bundle+"@") ||
				!slices.Equal(j.Needs, deps) {
				return fmt.Errorf("incorrect source job %s", id)
			}
		}
		call := w.Jobs["release"].Steps[0].With
		if w.Jobs["check"].Steps[0].With["component"] != source ||
			w.Jobs[source].If != "${{ needs.check.outputs.build == 'true' }}" ||
			call["artifact-id"] != "${{ needs['"+source+"'].outputs.artifact-id }}" ||
			call["component"] != source {
			return fmt.Errorf("incorrect source selection or receipt binding")
		}
		return deliveryGate("release", source, w.Jobs["release"].If)
	}
	if product != "" {
		if len(names) != 1 || names[0] != product {
			return fmt.Errorf("expected a single agentic component")
		}
		bundles := map[string]string{"check": "check", "lint": "lint", product: "build", "publish": "publish", "release": "release"}
		for id, bundle := range bundles {
			j := w.Jobs[id]
			if !strings.Contains(j.Steps[0].Uses, "/composites/agentic/"+bundle+"@") {
				return fmt.Errorf("incorrect %s bundle", id)
			}
			required := map[string][]string{"lint": {"check"}, product: {"check", "lint"}, "publish": {"check", "lint", product}, "release": {"check", "lint", product, "publish"}}[id]
			if !slices.Equal(j.Needs, required) {
				return fmt.Errorf("incorrect dependencies for %s", id)
			}
			if id == "publish" || id == "release" {
				if err := deliveryGate(id, product, j.If); err != nil {
					return err
				}
			}
		}
		return nil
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

// Only accept independent, mandatory conjuncts. Substring matches would
// also accept a guard bypassed by an OR, negation or quoted expression.
func deliveryGate(id, product, condition string) error {
	required := []string{
		"!cancelled()", "github.event_name == 'push'", "github.ref_type == 'tag'",
		"needs.check.result == 'success'", "needs.check.outputs.tag == github.ref_name",
		"needs.lint.result == 'success'", "needs.check.outputs.build == 'true'",
		"needs['" + product + "'].result == 'success'",
	}
	if id == "release" && os.Getenv("SOURCE_COMPONENT") == "" {
		required = append(required, "needs.publish.result == 'success'")
	}
	expr := strings.TrimSpace(condition)
	if !strings.HasPrefix(expr, "${{") || !strings.HasSuffix(expr, "}}") {
		return fmt.Errorf("invalid %s condition", id)
	}
	terms := strings.Split(expr[3:len(expr)-2], "&&")
	for i := range terms {
		terms[i] = strings.TrimSpace(terms[i])
	}
	for _, guard := range required {
		if !slices.Contains(terms, guard) {
			return fmt.Errorf("missing %s gate: %s", id, guard)
		}
	}
	if len(terms) != len(required) {
		return fmt.Errorf("unexpected %s condition", id)
	}
	return nil
}
func selectsBuild(paths []string) bool {
	for _, p := range paths {
		if os.Getenv("SOURCE_COMPONENT") != "" && strings.HasSuffix(p, ".md") &&
			p != "README.md" && p != "CHANGELOG.md" && p != "ACCEPTANCE.md" && p != "AGENTS.md" &&
			!strings.HasPrefix(p, "docs/") {
			return true
		}
		if strings.HasSuffix(p, ".md") || p == "lychee.toml" || p == "cliff.toml" || p == "renovate.json" || p == ".gitignore" ||
			p == ".github/workflows/maintenance.yaml" || p == ".github/workflows/release.yaml" {
			continue
		}
		return true
	}
	return false
}

func sourceLint(raw string) ([]byte, error) {
	var checks map[string][]string
	if err := json.Unmarshal([]byte(raw), &checks); err != nil || checks == nil {
		return nil, fmt.Errorf("invalid source lint lists")
	}
	for key, paths := range checks {
		if len(paths) == 0 {
			delete(checks, key)
		}
	}
	if paths := checks["ruff"]; len(paths) > 0 {
		checks["python"] = paths
		delete(checks, "ruff")
	}
	return json.Marshal(checks)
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
	product, source := os.Getenv("AGENTIC_PRODUCT"), os.Getenv("SOURCE_COMPONENT")
	if product != "" || source != "" {
		if source != "" {
			product = source
		} else if (product != "agentic-runtime" && product != "gondolin-image") || os.Getenv("GITHUB_REPOSITORY") != "tdesaules-agentic/"+product {
			log.Fatal("unknown product")
		}
		if err := validate(data, []string{product}); err != nil {
			log.Fatal(err)
		}
		var paths []string
		full := os.Getenv("PUSH_FULL")
		if err := json.Unmarshal([]byte(os.Getenv("PUSH_FILES")), &paths); err != nil || paths == nil || (full != "true" && full != "false") {
			log.Fatal("invalid push selection")
		}
		f, err := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			log.Fatal(err)
		}
		sourceFull := source != "" && (os.Getenv("GITHUB_REF") == "refs/heads/main" || os.Getenv("GITHUB_REF_TYPE") == "tag")
		if source != "" {
			lint, err := sourceLint(os.Getenv("PUSH_CHECKS"))
			if err != nil {
				log.Fatal(err)
			}
			if _, err := fmt.Fprintf(f, "lint=%s\n", lint); err != nil {
				log.Fatal(err)
			}
		}
		if _, err = fmt.Fprintf(f, "build=%t\n", full == "true" || sourceFull || selectsBuild(paths)); err != nil {
			log.Fatal(err)
		}
		if err = f.Close(); err != nil {
			log.Fatal(err)
		}
		return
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
