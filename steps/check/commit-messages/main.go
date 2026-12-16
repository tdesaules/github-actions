// Validate the Conventional Commit contract of the skills collection.
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

func git(args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	b, e := cmd.Output()
	if e != nil {
		log.Fatalf("git %q: %v", args, e)
	}
	return strings.TrimSuffix(string(b), "\n")
}

var (
	subject       = regexp.MustCompile(`^(feat|fix|perf|build|chore|ci|docs|refactor|revert|style|test)\(([a-z0-9][a-z0-9-]*)\)!?: (.+)$`)
	breaking      = regexp.MustCompile(`(?i)^breaking[ -]change\s*:`)
	validBreaking = regexp.MustCompile(`^BREAKING[ -]CHANGE: \S`)
	trailer       = regexp.MustCompile(`^(BREAKING CHANGE|[a-zA-Z0-9-]+)(: | #)`)
	semver        = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$`)
	objectID      = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)
	skillPath     = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)/SKILL.md$`)
)

const repositoryScopes = "actions agents ci deps docs readme release repo tests"

func message(text string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	m := subject.FindStringSubmatch(lines[0])
	if m == nil || strings.TrimLeftFunc(m[3], unicode.IsSpace) != m[3] {
		return "", fmt.Errorf("expected type(scope): description or type(scope)!: description")
	}
	if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
		return "", fmt.Errorf("separate the body with a blank line")
	}
	reason, footers := false, false
	for _, line := range lines[1:] {
		if breaking.MatchString(line) && !validBreaking.MatchString(line) {
			return "", fmt.Errorf("expected BREAKING CHANGE: <migration details>")
		}
		if trailer.MatchString(line) {
			footers = true
		}
		if !footers && strings.TrimSpace(line) != "" {
			reason = true
		}
	}
	if !reason {
		return "", fmt.Errorf("add a body explaining why the change is needed before any trailers")
	}
	return m[2], nil
}

func validateScope(scope string, names map[string]bool) error {
	if len(names) == 0 {
		if !strings.Contains(" "+repositoryScopes+" ", " "+scope+" ") {
			return fmt.Errorf("no skill affected; expected a repository scope (%s)", repositoryScopes)
		}
		return nil
	}
	var changed []string
	for name := range names {
		changed = append(changed, name)
	}
	sort.Strings(changed)
	want := "skills"
	if len(changed) == 1 {
		want = changed[0]
	}
	if scope != want {
		return fmt.Errorf("expected scope (%s), got (%s) for %s", want, scope, strings.Join(changed, ", "))
	}
	return nil
}

// Inspect both Git trees so deletions and renames keep their original owners.
func affected(sha string) map[string]bool {
	roots := map[string]bool{}
	for _, path := range strings.Split(git("diff-tree", "--root", "--no-commit-id", "--no-renames", "-r", "-z", "--name-only", sha), "\x00") {
		if n, _, ok := strings.Cut(path, "/"); ok {
			roots[n] = true
		}
	}
	names := map[string]bool{}
	for _, ref := range strings.Fields(git("rev-list", "--parents", "-1", sha)) {
		for _, path := range strings.Split(git("ls-tree", "-rz", "--name-only", ref), "\x00") {
			if m := skillPath.FindStringSubmatch(path); m != nil && roots[m[1]] {
				names[m[1]] = true
			}
		}
	}
	return names
}

func check(sha, tag string) error {
	text := git("show", "-s", "--format=%B", sha)
	scope, err := message(text)
	if err != nil {
		return err
	}
	title, _, _ := strings.Cut(text, "\n")
	const prefix = "chore(release): version "
	legacy := title == "chore(release): prepare 1.0.0"
	if tag != "" || strings.HasPrefix(title, prefix) || legacy {
		v := strings.TrimPrefix(title, prefix)
		if legacy {
			v = "1.0.0"
		}
		if !semver.MatchString(v) || tag != "" && tag != v || !legacy && title != prefix+v {
			return fmt.Errorf("expected a version commit matching the annotated tag")
		}
		ref := "refs/tags/" + v
		if git("cat-file", "-t", ref) != "tag" || git("rev-parse", ref+"^{commit}") != sha {
			return fmt.Errorf("release tag does not identify this commit")
		}
		return nil
	}
	if os.Getenv("EXPLICIT_COMPONENTS") == "true" {
		return catalogScope(sha, scope)
	}
	return validateScope(scope, affected(sha))
}

func catalogScope(sha, scope string) error {
	owners := map[string]bool{}
	paths := strings.Split(git("diff-tree", "--root", "--no-commit-id", "--no-renames", "-r", "-z", "--name-only", sha), "\x00")
	for _, ref := range strings.Fields(git("rev-list", "--parents", "-1", sha)) {
		for _, p := range strings.Split(git("ls-tree", "-rz", "--name-only", ref), "\x00") {
			dir, ok := strings.CutSuffix(p, "/cliff.toml")
			if !ok {
				continue
			}
			kind, rel, ok := strings.Cut(dir, "/")
			if !ok || (kind != "steps" && kind != "composites") {
				continue
			}
			for _, file := range paths {
				if strings.HasPrefix(file, dir+"/") || kind == "steps" && strings.HasPrefix(file, rel+"/") {
					owners[strings.TrimSuffix(kind, "s")+"-"+strings.ReplaceAll(rel, "/", "-")] = true
					break
				}
			}
		}
	}
	if len(owners) == 0 {
		if !strings.Contains(" actions agents bootstrap build catalog ci deps docs lint maintenance oci readme release repo scripts security shared tests workflow ", " "+scope+" ") {
			return fmt.Errorf("unknown repository scope %s", scope)
		}
		return nil
	}
	want := "catalog"
	if len(owners) == 1 {
		for owner := range owners {
			want = owner
		}
	}
	if scope != want {
		return fmt.Errorf("expected scope (%s) for %d component(s)", want, len(owners))
	}
	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("commit-messages 2")
		return
	}
	tag := os.Getenv("TAG")
	head := git("rev-parse", "HEAD")
	commits := []string{head}
	if tag == "" {
		base := os.Getenv("BEFORE")
		if os.Getenv("EXPLICIT_COMPONENTS") == "true" && objectID.MatchString(base) && strings.Trim(base, "0") == "" {
			base = git("merge-base", "origin/main", head)
		}
		if !objectID.MatchString(base) || len(base) != len(head) || strings.Trim(base, "0") == "" {
			log.Fatal("expected resolved base SHA for this checkout")
		}
		commits = strings.Fields(git("rev-list", "--no-merges", base+".."+head))
	}
	failed := 0
	for _, sha := range commits {
		if err := check(sha, tag); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", sha, err)
			failed++
		}
	}
	fmt.Printf("Checked %d commit(s); %d invalid\n", len(commits), failed)
	if failed != 0 {
		os.Exit(1)
	}
}
