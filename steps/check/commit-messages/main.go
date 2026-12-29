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
		if os.Getenv("AGENTIC_PRODUCT") != "" || os.Getenv("SOURCE_COMPONENT") != "" {
			parent := git("rev-parse", sha+"^")
			if git("rev-list", "--parents", "-1", sha) != sha+" "+parent ||
				git("diff", "--name-only", parent, sha) != "CHANGELOG.md" ||
				git("for-each-ref", "--format=%(contents:subject)", ref) != "Release "+v ||
				strings.TrimSpace(git("for-each-ref", "--format=%(contents:body)", ref)) != "Source: "+parent ||
				!strings.HasPrefix(git("show", sha+":CHANGELOG.md"), "# Changelog\n\n## "+v+"\n") ||
				exec.Command("git", "merge-base", "--is-ancestor", sha, "refs/remotes/origin/main").Run() != nil {
				return fmt.Errorf("release must be the annotated changelog commit on main")
			}
		}
		return nil
	}
	if os.Getenv("SOURCE_COMPONENT") != "" {
		paths := strings.Split(git("diff-tree", "--root", "--no-commit-id", "--no-renames", "-r", "-z", "--name-only", sha), "\x00")
		return productScope(os.Getenv("SOURCE_SCOPE"), scope, paths, true)
	}
	if product := os.Getenv("AGENTIC_PRODUCT"); product != "" {
		paths := strings.Split(git("diff-tree", "--root", "--no-commit-id", "--no-renames", "-r", "-z", "--name-only", sha), "\x00")
		return agenticScope(product, scope, paths)
	}
	if os.Getenv("EXPLICIT_COMPONENTS") == "true" {
		return catalogScope(sha, scope)
	}
	return validateScope(scope, affected(sha))
}

func agenticScope(product, scope string, paths []string) error {
	owner := map[string]string{"agentic-runtime": "runtime", "gondolin-image": "guest"}[product]
	return productScope(owner, scope, paths, false)
}

func sourceDoc(path string) bool {
	return path == "README.md" || path == "CHANGELOG.md" || path == "ACCEPTANCE.md" ||
		path == "AGENTS.md" || strings.HasPrefix(path, "docs/")
}

func productScope(owner, scope string, paths []string, source bool) error {
	if !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(owner) {
		return fmt.Errorf("invalid product scope %q", owner)
	}
	matched, docs := false, false
	for _, path := range paths {
		var scopes string
		switch {
		case path == "":
			continue
		case strings.HasPrefix(path, ".github/workflows/"), path == "cliff.toml", path == "lychee.toml":
			scopes = "ci actions"
		case source && strings.HasSuffix(path, ".md") && !sourceDoc(path):
			// Source packages can ship Markdown as executable instructions.
			scopes = owner
		case path == "README.md" || strings.HasSuffix(path, ".md"):
			docs = true
			continue
		case strings.HasPrefix(path, "tests/") || path == "test.sh":
			scopes = owner + " tests"
		case path == "renovate.json":
			scopes = owner + " deps ci"
		case path == "Containerfile" || path == ".containerignore":
			scopes = owner + " deps ci"
		case path == "development.json" || path == "package.json" || path == "package-lock.json":
			scopes = owner + " deps"
		default:
			scopes = owner
		}
		if !strings.Contains(" "+scopes+" ", " "+scope+" ") {
			return fmt.Errorf("scope %q does not match %s", scope, path)
		}
		matched = true
	}
	if !matched && !(docs && (scope == "docs" || scope == "readme")) {
		return fmt.Errorf("scope %q does not match %s paths", scope, owner)
	}
	return nil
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

// A force-push can replace the branch with a commit on a newer main.
// before..HEAD would then validate unrelated main history. Keep the net
// push diff for file selection; only the commit-message range changes.
func pushBase(before, head string) (string, error) {
	if !objectID.MatchString(before) || len(before) != len(head) {
		return "", fmt.Errorf("expected resolved base SHA for this checkout")
	}
	zero := strings.Trim(before, "0") == ""
	if os.Getenv("EXPLICIT_COMPONENTS") == "true" || os.Getenv("AGENTIC_PRODUCT") != "" || os.Getenv("SOURCE_COMPONENT") != "" {
		if zero || exec.Command("git", "merge-base", "--is-ancestor", before, head).Run() != nil {
			if os.Getenv("GITHUB_REF") == "refs/heads/main" {
				return "", fmt.Errorf("cannot infer a safe validation base for rewritten main")
			}
			return git("merge-base", "origin/main", head), nil
		}
	}
	if zero {
		return "", fmt.Errorf("expected nonzero base SHA")
	}
	return before, nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("commit-messages 2")
		return
	}
	tag := os.Getenv("TAG")
	head := git("rev-parse", "HEAD")
	product := os.Getenv("AGENTIC_PRODUCT")
	source := os.Getenv("SOURCE_COMPONENT")
	if source != "" {
		if product != "" || !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(source) ||
			head != os.Getenv("GITHUB_SHA") || os.Getenv("GITHUB_EVENT_NAME") != "push" ||
			(tag != "" && os.Getenv("GITHUB_REF") != "refs/tags/"+tag) ||
			(tag == "" && !strings.HasPrefix(os.Getenv("GITHUB_REF"), "refs/heads/")) {
			log.Fatal("source push identity mismatch")
		}
	}
	if product != "" {
		if os.Getenv("GITHUB_REPOSITORY") != "tdesaules-agentic/"+product || head != os.Getenv("GITHUB_SHA") ||
			os.Getenv("GITHUB_EVENT_NAME") != "push" ||
			(tag != "" && os.Getenv("GITHUB_REF") != "refs/tags/"+tag) ||
			(tag == "" && !strings.HasPrefix(os.Getenv("GITHUB_REF"), "refs/heads/")) {
			log.Fatal("agentic push identity mismatch")
		}
	}
	commits := []string{head}
	if tag == "" {
		before := os.Getenv("BEFORE")
		if (product != "" || source != "") && os.Getenv("GITHUB_REF") == "refs/heads/main" && before == strings.Repeat("0", len(head)) {
			// The very first product push has no prior main history to exclude.
			commits = strings.Fields(git("rev-list", "--no-merges", head))
		} else {
			base, err := pushBase(before, head)
			if err != nil {
				log.Fatal(err)
			}
			commits = strings.Fields(git("rev-list", "--no-merges", base+".."+head))
		}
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
