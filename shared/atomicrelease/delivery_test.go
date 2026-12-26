package atomicrelease

import (
	"os"
	"testing"
)

func TestDeliveryTag(t *testing.T) {
	parent := initRepo(t)
	const version = "1.2.3"
	if err := os.WriteFile("CHANGELOG.md", []byte("## [Unreleased]\n\n## [1.2.3] - 2026-12-25\n\n[1.2.3]: https://github.com/example/os\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit(t, "add", "CHANGELOG.md")
	runGit(t, "commit", "-m", "chore(release): version "+version)
	head := runGit(t, "rev-parse", "HEAD")
	t.Setenv("GITHUB_SHA", head)
	t.Setenv("GITHUB_EVENT_NAME", "push")
	t.Setenv("GITHUB_REF", "refs/tags/"+version)
	runGit(t, "tag", "-a", version, "-m", "Release "+version, "-m", "Source: "+parent)
	runGit(t, "update-ref", "refs/remotes/origin/main", parent)
	if _, err := DeliveryTag(version); err == nil {
		t.Fatal("accepted off-main tag")
	}
	runGit(t, "update-ref", "refs/remotes/origin/main", head)
	if got, err := DeliveryTag(version); err != nil || got != parent {
		t.Fatal(got, err)
	}
	runGit(t, "tag", "-d", version)
	runGit(t, "tag", version)
	if _, err := DeliveryTag(version); err == nil {
		t.Fatal("accepted lightweight tag")
	}
}
