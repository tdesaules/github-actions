package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestGraphRejectsWeakDeliveryAndOrphans(t *testing.T) {
	data := "jobs:\n"
	for name, needs := range map[string]string{"check": "[]", "lint": "[check]", "os": "[check, lint]", "iso": "[check, lint, os]", "publish": "[check, lint, os, iso]", "release": "[check, lint, os, iso, publish]"} {
		path := "atomic/" + name
		if name == "lint" {
			path = name
		}
		data += fmt.Sprintf("  %s:\n    needs: %s\n    if: %q\n    steps:\n    - uses: tdesaules/github-actions/composites/%s@%s\n", name, needs, gate(name), path, strings.Repeat("a", 40))
	}
	if err := graph([]byte(data)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		data + "  extra: {}\n",
		strings.Replace(data, "needs.publish.result == 'success'", "needs.publish.result == 'skipped'", 1),
		strings.Replace(data, "needs.iso.result == 'success'", "needs.iso.result == 'success' || true", 1),
		strings.Replace(data, "[check, lint, os]", "[check, lint]", 1),
	} {
		if graph([]byte(bad)) == nil {
			t.Fatal("unsafe graph accepted")
		}
	}
}

func TestNetSelection(t *testing.T) {
	files := []string{"docs/a b.md", "recipes/recipe.yml", ".github/workflows/development.yaml", "files/system/usr/libexec/helper"}
	for _, tc := range []struct {
		changed          []string
		full, tag, build bool
		groups           int
	}{
		{nil, false, false, false, 0}, {files[:1], false, false, false, 1}, {files[:1], true, false, false, 4},
		{[]string{"files/removed"}, false, false, true, 0}, {[]string{"recipes/removed", "docs/a b.md"}, false, false, true, 1},
		{nil, true, true, true, 4},
	} {
		lint, build := selectWork(files, tc.changed, tc.full, tc.tag)
		if build != tc.build || len(lint) != tc.groups {
			t.Fatal(tc, lint, build)
		}
	}
}

func TestCommitPathsNotFinalTree(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	git := func(args ...string) string {
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatal(string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.org")
	git("commit", "--allow-empty", "-m", "fixture")
	base := git("rev-parse", "HEAD")
	if err := os.WriteFile("cosign.pub", []byte("fixture"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "docs(docs): mislabel a trust change")
	bad := git("rev-parse", "HEAD")
	git("rm", "cosign.pub")
	git("commit", "-m", "fix(os): remove the test key")
	if checkCommits(base, "HEAD") == nil {
		t.Fatal("cancelled paths masked bad scope")
	}
	if err := checkCommits(bad, "HEAD"); err != nil {
		t.Fatal(err)
	}
}
