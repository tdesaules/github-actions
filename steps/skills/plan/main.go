// Resolve the exact source for each skill, independently of the workflow revision.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var semver = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var version = regexp.MustCompile(`(?m)^  version: "([0-9.]+)"$`)
var skill = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)/SKILL.md$`)

func git(args ...string) string {
	b, e := exec.Command("git", args...).Output()
	if e != nil {
		log.Fatalf("git %q: %v", args, e)
	}
	return strings.TrimSuffix(string(b), "\n")
}
func paths(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\x00"), "\x00")
}
func previous(ref string) string {
	for _, tag := range strings.Fields(git("tag", "--merged", ref, "--sort=-version:refname")) {
		if semver.MatchString(tag) {
			return tag
		}
	}
	return ""
}
func newer(a, b string) bool {
	for i, x := range strings.Split(a, ".") {
		y := strings.Split(b, ".")[i]
		if x != y {
			return len(x) > len(y) || len(x) == len(y) && x > y
		}
	}
	return false
}
func versions(ref string) map[string]string {
	v := map[string]string{}
	if ref == "" {
		return v
	}
	for _, path := range paths(git("ls-tree", "-rz", "--name-only", ref)) {
		if m := skill.FindStringSubmatch(path); m != nil {
			field := version.FindStringSubmatch(strings.SplitN(git("show", ref+":"+path), "\n---", 2)[0])
			if field == nil || !semver.MatchString(field[1]) {
				log.Fatal("invalid version: ", path)
			}
			v[m[1]] = field[1]
		}
	}
	return v
}
func resolve(tag string) string {
	if !semver.MatchString(tag) {
		log.Fatal("expected stable SemVer")
	}
	ref := "refs/tags/" + tag
	if git("cat-file", "-t", ref) != "tag" {
		log.Fatal("expected annotated tag")
	}
	sha := git("rev-parse", ref+"^{commit}")
	git("merge-base", "--is-ancestor", sha, "origin/main")
	subject := git("log", "-1", "--format=%s", sha)
	if subject != "chore(release): version "+tag && !(tag == "1.0.0" && subject == "chore(release): prepare 1.0.0") {
		log.Fatal("wrong release subject")
	}
	if !strings.HasPrefix(git("show", sha+":CHANGELOG.md"), "# Changelog\n\n## Unreleased\n\n## "+tag+" - ") {
		log.Fatal("missing tagged notes")
	}
	return sha
}
func origins(tag string, current map[string]string) map[string]string {
	result := map[string]string{}
	for tag != "" && len(result) < len(current) {
		sha := resolve(tag)
		base := previous(sha + "^")
		old := versions(base)
		if base == "" && tag != "1.0.0" || base != "" && !newer(tag, base) {
			log.Fatal("invalid catalog history")
		}
		here := versions(sha)
		changed := len(here) != len(old)
		for n, v := range here {
			if old[n] == v {
				continue
			}
			changed = true
			if old[n] == "" && v != "1.0.0" || old[n] != "" && !newer(v, old[n]) {
				log.Fatal("invalid version progression: ", n)
			}
			if current[n] == v && result[n] == "" {
				if !strings.Contains(git("show", sha+":"+n+"/CHANGELOG.md"), "\n## "+v+" - ") {
					log.Fatal("missing skill notes: ", n)
				}
				result[n] = sha
			}
		}
		// A repository-only bump records new root notes, but the original
		// source for every skill remains in an earlier annotated release.
		if !changed && (base == "" || git("diff", "--name-only", sha+"^", sha, "--") != "CHANGELOG.md" ||
			git("rev-parse", sha+"^") == git("rev-parse", "refs/tags/"+base+"^{commit}")) {
			log.Fatal("expected a changelog-only preparation after repository changes")
		}
		tag = base
	}
	if len(result) != len(current) {
		log.Fatal("incomplete source history")
	}
	return result
}
func classify(files, changes []string, all bool) (map[string][]string, map[string]bool) {
	lint := map[string][]string{}
	affected := map[string]bool{}
	selected := map[string]bool{}
	for _, p := range changes {
		selected[p] = true
		affected[strings.SplitN(p, "/", 2)[0]] = true
		if strings.HasPrefix(p, "skill/scripts/") || strings.HasPrefix(p, ".github/workflows/") {
			affected["*"] = true
		}
	}
	for _, p := range files {
		k := map[string]string{".py": "python", ".json": "json", ".toml": "toml", ".md": "markdownlint", ".sh": "shellcheck", ".yml": "yaml", ".yaml": "yaml"}[filepath.Ext(p)]
		if k == "" && filepath.Ext(p) == "" {
			b, _ := os.ReadFile(p)
			if regexp.MustCompile(`^#!.*\b(bash|sh)\b`).Match(b) {
				k = "shellcheck"
			}
		}
		if k != "" && (all || selected[p] || k == "python" && selected["ruff.toml"] || k == "markdownlint" && selected[".markdownlint.json"]) {
			lint[k] = append(lint[k], p)
		}
		if strings.HasPrefix(p, ".github/workflows/") && k == "yaml" && (all || selected[p] || selected[".github/actionlint.yaml"]) {
			lint["actionlint"] = append(lint["actionlint"], p)
		}
		if p == "renovate.json" && (all || selected[p]) {
			lint["renovate"] = []string{p}
		}
	}
	return lint, affected
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-plan 1")
		return
	}
	head := git("rev-parse", "HEAD")
	target, tag := head, ""
	event := os.Getenv("GITHUB_EVENT_NAME")
	ref := os.Getenv("GITHUB_REF")
	before := os.Getenv("BEFORE")
	var changed []string
	switch {
	case event == "workflow_dispatch" && ref == "refs/heads/main":
		tag = os.Getenv("RECOVERY_TAG")
		target = resolve(tag)
	case event == "push" && strings.HasPrefix(ref, "refs/tags/"):
		tag = strings.TrimPrefix(ref, "refs/tags/")
		if resolve(tag) != head {
			log.Fatal("tag moved")
		}
	case event == "push" && strings.HasPrefix(ref, "refs/heads/"):
		if len(before) != len(head) || !regexp.MustCompile(`^[0-9a-f]+$`).MatchString(before) {
			log.Fatal("missing before SHA")
		}
		if strings.Trim(before, "0") == "" {
			before = git("merge-base", "origin/main", head)
		}
		if exec.Command("git", "cat-file", "-e", before+"^{commit}").Run() != nil {
			git("fetch", "--no-tags", "origin", before)
		}
		changed = paths(git("diff", "--no-renames", "--name-only", "-z", before, head, "--"))
	default:
		log.Fatal("expected push or recovery from main")
	}
	files := paths(git("ls-tree", "-rz", "--name-only", target))
	fullChecks := tag != "" || ref == "refs/heads/main"
	lint, affected := classify(files, changed, fullChecks)
	values := versions(target)
	sources := map[string]string{}
	if tag != "" {
		sources = origins(tag, values)
	} else {
		for n := range values {
			if affected[n] || affected["*"] {
				sources[n] = target
			}
		}
	}
	f, e := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	testSuite := fullChecks || affected["*"] || affected["tests"] || affected[".github"] || affected["skill"] || affected["cliff.toml"] || len(sources) > 0
	for k, v := range map[string]any{"target": target, "tag": tag, "before": before, "full-checks": fullChecks, "lint": lint, "has-lint": strconv.FormatBool(len(lint) > 0), "test-suite": testSuite, "sources": sources, "versions": values} {
		s, ok := v.(string)
		if !ok {
			b, _ := json.Marshal(v)
			s = string(b)
		}
		if strings.ContainsAny(s, "\r\n") {
			log.Fatal("invalid output")
		}
		if _, e = fmt.Fprintln(f, k+"="+s); e != nil {
			log.Fatal(e)
		}
	}
}
