package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testHistory(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git("init", "-q", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.org")
	for _, name := range []string{"alpha", "beta"} {
		if err := os.Mkdir(name, 0755); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, name+"/SKILL.md", "---\nmetadata:\n  version: \"1.0.0\"\n---\n")
		writeFixture(t, name+"/CHANGELOG.md", "# Changelog\n\n## Unreleased\n\n## 1.0.0 - 2026-01-01\n")
	}
	git("add", ".")
	git("commit", "-qm", "feat(skills): introduce a coupled pair", "-m", "Exercise ownership.")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
}

func writeFixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestPushRange(t *testing.T) {
	checker := filepath.Join(t.TempDir(), "check")
	if out, err := exec.Command("go", "build", "-o", checker, "../../check/commit-messages").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	testHistory(t)
	base := git("rev-parse", "HEAD")
	writeFixture(t, "alpha/a b", "updated")
	git("add", ".")
	git("commit", "-qm", "fix(beta): wrong scope", "-m", "Exercise an earlier invalid commit.")
	bad := git("rev-parse", "HEAD")
	writeFixture(t, "README.md", "usage")
	git("add", ".")
	git("commit", "-qm", "docs(readme): explain usage", "-m", "Document installation.")
	t.Setenv("GITHUB_EVENT_NAME", "push")
	t.Setenv("GITHUB_REF", "refs/heads/topic")
	t.Setenv("TAG", "")
	for _, before := range []string{base, strings.Repeat("0", len(base))} {
		t.Setenv("BEFORE", before)
		t.Setenv("GITHUB_OUTPUT", "outputs")
		writeFixture(t, "outputs", "")
		main()
		out, err := os.ReadFile("outputs")
		if err != nil || !strings.Contains(string(out), "before="+base+"\n") {
			t.Fatalf("unexpected push base: %s, %v", out, err)
		}
		t.Setenv("BEFORE", base)
		log, err := exec.Command(checker).CombinedOutput()
		if err == nil || !strings.Contains(string(log), bad+": expected scope (alpha)") || !strings.Contains(string(log), "Checked 2 commit(s); 1 invalid") {
			t.Fatalf("unexpected checker result: %s, %v", log, err)
		}
	}
}

func TestOriginsAcrossCatalogPatchAndRemoval(t *testing.T) {
	testHistory(t)
	release := func(tag string) string {
		writeFixture(t, "CHANGELOG.md", "# Changelog\n\n## Unreleased\n\n## "+tag+" - 2026-01-01\n")
		git("add", ".")
		git("commit", "-qm", "chore(release): version "+tag)
		git("tag", "-a", tag, "-m", tag)
		git("update-ref", "refs/remotes/origin/main", "HEAD")
		return git("rev-parse", "HEAD")
	}
	first := release("1.0.0")
	writeFixture(t, "alpha/notes", "not part of alpha 1.0.0")
	git("add", ".")
	git("commit", "-qm", "docs(alpha): clarify usage")
	writeFixture(t, "beta/SKILL.md", "---\nmetadata:\n  version: \"1.1.0\"\n---\n")
	writeFixture(t, "beta/CHANGELOG.md", "# Changelog\n\n## Unreleased\n\n## 1.1.0 - 2026-01-01\n")
	second := release("1.1.0")
	git("commit", "--allow-empty", "-qm", "fix(ci): repair lint")
	release("1.1.1")
	if got := origins("1.1.1", versions("HEAD")); got["alpha"] != first || got["beta"] != second {
		t.Fatal(got)
	}
	git("rm", "-qr", "alpha")
	git("commit", "-qm", "chore(alpha)!: retire alpha")
	release("2.0.0")
	if got := origins("2.0.0", versions("HEAD")); len(got) != 1 || got["beta"] != second {
		t.Fatal(got)
	}
}

func TestSelection(t *testing.T) {
	files := []string{"helm/a.md", "commit/b.md", "x.py"}
	l, a := classify(files, []string{"helm/a.md", "removed/a.md"}, false)
	if len(l["markdownlint"]) != 1 || a["commit"] || !a["helm"] || !a["removed"] {
		t.Fatal(l, a)
	}
	l, a = classify(files, []string{"helm/a.md"}, true)
	if len(l["markdownlint"]) != 2 || len(l["python"]) != 1 || !a["helm"] || a["commit"] || a["*"] {
		t.Fatal(l, a)
	}
	_, a = classify(files, []string{"skill/scripts/validate.py"}, false)
	if !a["*"] || !newer("1.10.0", "1.9.9") {
		t.Fatal(a)
	}
}
