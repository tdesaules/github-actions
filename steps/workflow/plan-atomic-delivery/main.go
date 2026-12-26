package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/tdesaules/github-actions/shared/atomicrelease"
	"github.com/tdesaules/github-actions/shared/workflow"
	"go.yaml.in/yaml/v3"
)

var subject = regexp.MustCompile(`^(?:feat|fix|perf|ci|build|chore|test|refactor|docs|style|revert)\(([a-z0-9-]+)\)!?: \S`)
var object = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func owns(scope, path string) bool {
	switch scope {
	case "os":
		return strings.HasPrefix(path, "files/") || strings.HasPrefix(path, "recipes/") || path == "cosign.pub"
	case "iso":
		return strings.HasPrefix(path, "iso/")
	case "ci", "actions":
		return strings.HasPrefix(path, ".github/workflows/") || strings.HasPrefix(path, ".github/scripts/") || path == "lychee.toml" || path == "cliff.toml"
	case "deps":
		return path == "renovate.json" || strings.HasPrefix(path, ".github/workflows/") || strings.HasPrefix(path, "recipes/")
	case "docs":
		return strings.HasSuffix(path, ".md") || strings.HasPrefix(path, "docs/")
	case "repo":
		return path == ".gitignore" || path == "LICENSE" || path == ".gitattributes"
	}
	return false
}

func checkCommits(base, head string) error {
	raw, err := workflow.Git("rev-list", "--no-merges", base+".."+head)
	if err != nil {
		return err
	}
	for _, sha := range strings.Fields(raw) {
		title, err := workflow.Git("show", "-s", "--format=%s", sha)
		if err != nil {
			return err
		}
		if v, ok := strings.CutPrefix(strings.TrimSpace(title), "chore(release): version "); ok && atomicrelease.Stable.MatchString(v) {
			tag, err := workflow.Git("rev-parse", "refs/tags/"+v+"^{commit}")
			kind, kerr := workflow.Git("cat-file", "-t", "refs/tags/"+v)
			files, ferr := workflow.Paths(sha+"^", sha)
			if err == nil && kerr == nil && ferr == nil && strings.TrimSpace(kind) == "tag" && strings.TrimSpace(tag) == sha && slices.Equal(files, []string{"CHANGELOG.md"}) {
				continue
			}
			return fmt.Errorf("%s: invalid version commit", sha)
		}
		match := subject.FindStringSubmatch(title)
		if match == nil {
			return fmt.Errorf("%s: scoped conventional subject required", sha)
		}
		names, err := workflow.Git("diff-tree", "--root", "--no-commit-id", "--no-renames", "-r", "-z", "--name-only", sha)
		if err != nil {
			return err
		}
		for _, p := range workflow.SplitPaths(names) {
			if !owns(match[1], p) {
				return fmt.Errorf("%s: scope %s does not own %q", sha, match[1], p)
			}
		}
	}
	return nil
}

func graph(data []byte) error {
	type job struct {
		Needs []string
		If    string
		Steps []struct{ Uses, Run string }
	}
	var w struct{ Jobs map[string]job }
	if err := yaml.Unmarshal(data, &w); err != nil {
		return err
	}
	want := map[string][]string{"check": nil, "lint": {"check"}, "os": {"check", "lint"}, "iso": {"check", "lint", "os"}, "publish": {"check", "lint", "os", "iso"}, "release": {"check", "lint", "os", "iso", "publish"}}
	if len(w.Jobs) != len(want) {
		return fmt.Errorf("unexpected Atomic job inventory")
	}
	for name, deps := range want {
		j := w.Jobs[name]
		path := "atomic/" + name
		if name == "lint" {
			path = name
		}
		prefix := "tdesaules/github-actions/composites/" + path + "@"
		if len(j.Steps) != 1 || j.Steps[0].Run != "" || !slices.Equal(j.Needs, deps) || !strings.HasPrefix(j.Steps[0].Uses, prefix) || !object.MatchString(strings.TrimPrefix(j.Steps[0].Uses, prefix)) {
			return fmt.Errorf("incorrect %s job wiring", name)
		}
		if strings.Join(strings.Fields(j.If), " ") != gate(name) {
			return fmt.Errorf("incorrect %s selection or dependency gate", name)
		}
	}
	return nil
}

// Require the canonical expression, not a list of substrings that could be
// bypassed by appending an unrelated disjunction.
func gate(job string) string {
	if job == "check" {
		return ""
	}
	expr := "!cancelled() && needs.check.result == 'success'"
	if job == "lint" {
		return "${{ " + expr + " && needs.check.outputs.has-lint == 'true' }}"
	}
	expr += " && ((needs.check.outputs.has-lint == 'true' && needs.lint.result == 'success') || (needs.check.outputs.has-lint == 'false' && needs.lint.result == 'skipped'))"
	expr += " && needs.check.outputs.os == 'true'"
	if job != "os" {
		expr += " && needs.os.result == 'success' && needs.check.outputs.iso == 'true'"
	}
	if job == "publish" || job == "release" {
		expr += " && needs.iso.result == 'success' && github.event_name == 'push' && github.ref_type == 'tag' && needs.check.outputs.tag == github.ref_name"
	}
	if job == "release" {
		expr += " && needs.publish.result == 'success'"
	}
	return "${{ " + expr + " }}"
}

func selectWork(tracked, changed []string, full, tag bool) (map[string][]string, bool) {
	build := tag
	selected := map[string]bool{}
	for _, p := range changed {
		selected[p] = true
		build = build || owns("os", p) || owns("iso", p) || p == ".github/workflows/development.yaml"
	}
	lint := map[string][]string{}
	for _, p := range tracked {
		if !full && !selected[p] {
			continue
		}
		var key string
		switch filepath.Ext(p) {
		case ".yml", ".yaml":
			key = "yaml"
			if strings.HasPrefix(p, ".github/workflows/") {
				key = "actionlint"
			}
		case ".toml":
			key = "toml"
		case ".md":
			key = "markdownlint"
		case ".json":
			key = "json"
		case ".sh":
			key = "shellcheck"
		default:
			if strings.HasPrefix(p, "files/system/usr/libexec/") {
				key = "shellcheck"
			}
		}
		if key != "" {
			lint[key] = append(lint[key], p)
		}
		if p == "renovate.json" {
			lint["renovate"] = []string{p}
		}
	}
	return lint, build
}

func run() error {
	head, ref := os.Getenv("GITHUB_SHA"), os.Getenv("GITHUB_REF")
	got, err := workflow.Git("rev-parse", "HEAD")
	if err != nil || !object.MatchString(head) || strings.TrimSpace(got) != head || os.Getenv("GITHUB_EVENT_NAME") != "push" {
		return fmt.Errorf("expected exact push checkout")
	}
	data, err := os.ReadFile(".github/workflows/development.yaml")
	if err != nil {
		return err
	}
	if err = graph(data); err != nil {
		return err
	}
	all, err := workflow.Git("ls-files", "-z")
	if err != nil {
		return err
	}
	files := workflow.SplitPaths(all)
	if !slices.Contains(files, "recipes/recipe.yml") || !slices.Contains(files, "cosign.pub") {
		return fmt.Errorf("missing Atomic recipe or trust root")
	}
	var changed []string
	tag, version := "", "0.1.0"
	if strings.HasPrefix(ref, "refs/tags/") {
		tag = strings.TrimPrefix(ref, "refs/tags/")
		if _, err = atomicrelease.DeliveryTag(tag); err != nil {
			return err
		}
		version = tag
	} else if strings.HasPrefix(ref, "refs/heads/") {
		base := os.Getenv("BEFORE")
		if !object.MatchString(base) || len(base) != len(head) {
			return fmt.Errorf("invalid push base")
		}
		if strings.Trim(base, "0") == "" {
			if ref == "refs/heads/main" {
				return fmt.Errorf("missing main history")
			}
			raw, err := workflow.Git("merge-base", "refs/remotes/origin/main", head)
			if err != nil {
				return err
			}
			base = strings.TrimSpace(raw)
		}
		changed, err = workflow.Paths(base, head)
		if err != nil {
			return err
		}
		commits := base
		if os.Getenv("FORCED") == "true" {
			if ref == "refs/heads/main" {
				return fmt.Errorf("rewritten main")
			}
			raw, err := workflow.Git("merge-base", "refs/remotes/origin/main", head)
			if err != nil {
				return err
			}
			commits = strings.TrimSpace(raw)
		}
		if err = checkCommits(commits, head); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("invalid push ref")
	}
	lint, build := selectWork(files, changed, tag != "" || ref == "refs/heads/main", tag != "")
	for key, value := range map[string]any{"target": head, "version": version, "tag": tag, "lint": lint, "has-lint": len(lint) > 0, "os": build, "iso": build} {
		if err = workflow.Output(key, value); err != nil {
			return err
		}
	}
	return nil
}
func main() { workflow.Main("workflow-plan-atomic-delivery 1", run) }
