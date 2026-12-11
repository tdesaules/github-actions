package binaryrelease

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestViewerMetadataAndFixtures(t *testing.T) {
	fixtureRepo(t)
	old := Component
	t.Cleanup(func() { Component = old })
	for _, p := range []string{"Cargo.toml", "Cargo.lock"} {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		write(t, p, strings.ReplaceAll(string(b), "niri-tonic-files", "niri-tonic-viewer"))
	}
	before := commit(t, "feat: viewer identity")
	if e := LoadComponent(); e != nil {
		t.Fatal(e)
	}
	write(t, "tests/fixtures/table.md", "| a | b |")
	source := commit(t, "test: change table input")
	plan, e := MakePlan(PlanOptions{Event: "push", Ref: "refs/heads/main", SourceSHA: source, Before: before})
	if e != nil || !plan.HasTests || len(plan.BuildMatrix.Include) != 2 || plan.BuildMatrix.Include[0]["component"] != "niri-tonic-viewer" || plan.LintMatrix.Include[0]["id"] != "rust" {
		t.Fatalf("unexpected plan: %+v %v", plan, e)
	}
	for _, p := range []string{"Cargo.toml", "Cargo.lock"} {
		if e := updateVersion(p, "0.1.0", "1.0.0", p == "Cargo.lock"); e != nil {
			t.Fatal(e)
		}
	}
	write(t, "CHANGELOG.md", "## Unreleased\n\n## [1.0.0]\n")
	final := commit(t, "chore(release): prepare 1.0.0")
	if e := validateMetadata(source, final, "1.0.0"); e != nil {
		t.Fatal(e)
	}
}

func TestSHA256CliffHistoryPreservesTagsAndDetachedHead(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, e := Git("init", "-q", "--object-format=sha256", "-b", "main"); e != nil {
		t.Fatal(e)
	}
	t.Setenv("GIT_AUTHOR_NAME", "Viewer")
	t.Setenv("GIT_COMMITTER_NAME", "Viewer")
	t.Setenv("GIT_AUTHOR_EMAIL", "viewer@example.invalid")
	t.Setenv("GIT_COMMITTER_EMAIL", "viewer@example.invalid")
	write(t, "a", "first")
	first := commit(t, "feat: initial")
	if _, e := Git("tag", "-a", "1.0.0", "-m", "release"); e != nil {
		t.Fatal(e)
	}
	write(t, "a", "second")
	head := commit(t, "fix: after release")
	if _, e := Git("checkout", "--detach", head); e != nil {
		t.Fatal(e)
	}
	if e := Head(head); e != nil {
		t.Fatal(e)
	}
	if p, e := changed(strings.Repeat("0", 64), head); e != nil || p[0] != "a" {
		t.Fatalf("initial diff: %v %v", p, e)
	}
	dest := t.TempDir()
	if e := projectCliffHistory(dest); e != nil {
		t.Fatal(e)
	}
	subject, e := Git("-C", dest, "log", "--format=%s", "1.0.0..HEAD")
	if e != nil || subject != "fix: after release" {
		t.Fatalf("projected range: %q %v", subject, e)
	}
	if _, err := exec.LookPath("git-cliff"); err == nil {
		write(t, "cliff.toml", "[changelog]\nbody = \"{{ version }}\\n\"\n[git]\nconventional_commits = true\n")
		v, bump, e := releaseVersion(false, false, "cliff.toml")
		if e != nil || !bump || v != "1.0.1" {
			t.Fatalf("SHA-256 version: %s %t %v", v, bump, e)
		}
		if _, e = runCliff("--offline", "--no-exec", "--config", "cliff.toml", "--tag", v, "--output", "CHANGELOG.md"); e != nil {
			t.Fatal(e)
		}
		notes, e := os.ReadFile("CHANGELOG.md")
		if e != nil || !strings.Contains(string(notes), v) {
			t.Fatalf("unexpected release notes %s %v", notes, e)
		}
	}
	if len(first) != 64 {
		t.Fatal("wrong source format")
	}
}
