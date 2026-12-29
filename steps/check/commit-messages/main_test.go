package main

import (
	"os"
	"strings"
	"testing"
)

func TestMessage(t *testing.T) {
	for _, msg := range []string{"fix: missing", "fix(): empty", "fix(helm):missing space", "fix(helm):  double space", "FIX(helm): uppercase", "fix!(helm): wrong marker", "fix(helm): \t", "fix(helm): \u00a0"} {
		if _, err := message(msg + "\n\nReason"); err == nil {
			t.Errorf("accepted %q", msg)
		}
	}
	for _, body := range []string{"", "\nNo separator", "\n\n  ", "\n\nSigned-off-by: Example", "\n\nBREAKING CHANGE: only footer", "\n\nReason\n\nRefs: #1\nBREAKING CHANGE:", "\n\nReason\n\nbreaking change: invalid"} {
		if _, err := message("fix(helm): repair" + body); err == nil {
			t.Errorf("accepted %q", body)
		}
	}
	for _, msg := range []string{"fix(helm): repair\n\nThe schema rejected defaults.", "feat(github-actions)!: update\n\nSupport multiple products.\n\nBREAKING-CHANGE: migrate the interface"} {
		if _, err := message(msg); err != nil {
			t.Fatal(err)
		}
	}
}
func TestScope(t *testing.T) {
	for _, test := range []struct {
		scope string
		names []string
		ok    bool
	}{
		{"deps", nil, true}, {"helm", nil, false}, {"helm", []string{"helm"}, true}, {"container", []string{"helm"}, false}, {"skill", []string{"skill"}, true}, {"skills", []string{"skill"}, false}, {"skills", []string{"helm", "container"}, true}, {"helm", []string{"helm", "container"}, false}} {
		names := map[string]bool{}
		for _, n := range test.names {
			names[n] = true
		}
		if (validateScope(test.scope, names) == nil) != test.ok {
			t.Fatal(test)
		}
	}
}

func TestAgenticOwnership(t *testing.T) {
	for _, tt := range []struct {
		product, scope string
		files          []string
		ok             bool
	}{
		{"agentic-runtime", "runtime", []string{"README.md", "runtime/pi"}, true},
		{"agentic-runtime", "docs", []string{"README.md", "runtime/pi"}, false},
		{"gondolin-image", "actions", []string{".github/workflows/development.yaml", "cliff.toml"}, true},
		{"gondolin-image", "runtime", []string{"build.sh"}, false},
		{"gondolin-image", "deps", []string{"development.json", "build.sh"}, false},
	} {
		if (agenticScope(tt.product, tt.scope, tt.files) == nil) != tt.ok {
			t.Errorf("unexpected scope result: %+v", tt)
		}
	}
}

func TestSourceOwnership(t *testing.T) {
	for _, owner := range []string{"team", "templates"} {
		if productScope(owner, owner, []string{"definitions/one.md", "install.sh"}, true) != nil ||
			productScope(owner, "docs", []string{"definitions/one.md"}, true) == nil ||
			productScope(owner, "tests", []string{"tests/unit.py", "ACCEPTANCE.md"}, true) != nil ||
			productScope(owner, "docs", []string{"README.md", "docs/guide.md"}, true) != nil {
			t.Fatal("wrong source scope", owner)
		}
	}
}

func TestRewrittenBranchRange(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("EXPLICIT_COMPONENTS", "true")
	t.Setenv("GITHUB_REF", "refs/heads/topic")
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.org")
	commit := func(msg string) string {
		git("commit", "-qm", msg, "--allow-empty")
		return git("rev-parse", "HEAD")
	}
	root := commit("root")
	git("checkout", "-qb", "topic")
	old := commit("old branch")
	git("checkout", "-q", "main")
	base := commit("unrelated main change")
	git("update-ref", "refs/remotes/origin/main", base)
	head := commit("replacement")
	for before, want := range map[string]string{
		old: base, strings.Repeat("0", 40): base, strings.Repeat("a", 40): base, root: root,
	} {
		if got, err := pushBase(before, head); err != nil || got != want {
			t.Fatalf("%s: got %s, %v; want %s", before, got, err, want)
		}
	}
	t.Setenv("EXPLICIT_COMPONENTS", "")
	t.Setenv("AGENTIC_PRODUCT", "agentic-runtime")
	for _, before := range []string{old, strings.Repeat("0", 40)} {
		if got, err := pushBase(before, head); err != nil || got != base {
			t.Fatalf("agentic base: %s, %v; want %s", got, err, base)
		}
	}
	t.Setenv("GITHUB_REF", "refs/heads/main")
	if _, err := pushBase(old, head); err == nil {
		t.Fatal("rewritten main must not validate an empty range")
	}
}

func TestCatalogOwnership(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("EXPLICIT_COMPONENTS", "true")
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.org")
	for _, dir := range []string{"steps/lint/lychee", "composites/maintenance"} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/cliff.toml", nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("commit", "-qm", "feat(catalog): register components", "-m", "Test shared ownership.")
	if err := check(git("rev-parse", "HEAD"), ""); err != nil {
		t.Fatal(err)
	}
	git("rm", "-qr", "steps/lint/lychee")
	git("commit", "-qm", "fix(composite-maintenance): wrong owner", "-m", "Exercise deletions.")
	sha := git("rev-parse", "HEAD")
	if check(sha, "") == nil || catalogScope(sha, "step-lint-lychee") != nil {
		t.Fatal("incorrect deleted component ownership")
	}
}
func TestReleaseAndRename(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git("init", "-q", "-b", "main")
	git("config", "user.name", "test")
	git("config", "user.email", "test@example.com")
	if err := os.Mkdir("alpha", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("alpha/SKILL.md", nil, 0644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "feat(alpha): add skill", "-m", "Support a new workflow.")
	if err := check(git("rev-parse", "HEAD"), ""); err != nil {
		t.Fatal(err)
	}
	git("mv", "alpha", "beta")
	git("commit", "-qm", "refactor(skills): rename alpha", "-m", "Align with product names.")
	if err := check(git("rev-parse", "HEAD"), ""); err != nil {
		t.Fatal(err)
	}
	git("rm", "-qr", "beta")
	git("commit", "-qm", "chore(beta)!: retire beta", "-m", "Remove an obsolete workflow.")
	if err := check(git("rev-parse", "HEAD"), ""); err != nil {
		t.Fatal(err)
	}
	git("commit", "--allow-empty", "-qm", "chore(release): version 1.2.3", "-m", "Record the catalog snapshot.")
	sha := git("rev-parse", "HEAD")
	git("tag", "1.2.3")
	if check(sha, "1.2.3") == nil {
		t.Fatal("accepted lightweight tag")
	}
	git("tag", "-d", "1.2.3")
	git("tag", "-a", "1.2.3", "-m", "Release")
	if check(sha, "1.2.3") != nil || check(sha, "1.2.4") == nil {
		t.Fatal("incorrect tag check")
	}
}
