package atomicrelease

import (
	"fmt"
	"os"
	"strings"

	"github.com/tdesaules/github-actions/shared/workflow"
)

// DeliveryTag verifies the changelog-only protocol. ReadTag remains the
// evidence-in-Git protocol for existing consumers.
func DeliveryTag(version string) (string, error) {
	head := os.Getenv("GITHUB_SHA")
	if !Stable.MatchString(version) || os.Getenv("GITHUB_EVENT_NAME") != "push" ||
		os.Getenv("GITHUB_REF") != "refs/tags/"+version || !sha.MatchString(head) {
		return "", fmt.Errorf("expected a stable tag push")
	}
	ref := "refs/tags/" + version
	parent, err := git("show", "-s", "--format=%P", head)
	if err != nil || !sha.MatchString(parent) {
		return "", fmt.Errorf("expected a single source parent")
	}
	for _, check := range []struct {
		want string
		args []string
	}{
		{head, []string{"rev-parse", "HEAD"}},
		{"tag", []string{"cat-file", "-t", ref}},
		{head, []string{"rev-parse", ref + "^{commit}"}},
		{head, []string{"merge-base", head, "refs/remotes/origin/main"}},
		{"Release " + version + "\n\nSource: " + parent, []string{"for-each-ref", "--format=%(contents)", ref}},
		{"chore(release): version " + version, []string{"show", "-s", "--format=%s", head}},
		{"CHANGELOG.md", []string{"diff", "--name-only", "--no-renames", parent, head, "--"}},
		{"100644", []string{"ls-tree", "--format=%(objectmode)", head, "--", "CHANGELOG.md"}},
	} {
		if got, err := git(check.args...); err != nil || got != check.want {
			return "", fmt.Errorf("Atomic release identity mismatch: %s", check.args[0])
		}
	}
	notes, err := git("show", head+":CHANGELOG.md")
	if err != nil {
		return "", err
	}
	return parent, ValidateNotes(notes, version)
}

// PrepareDelivery only writes release refs. No registry access or candidate
// receipts are needed until GitHub delivers the tag push.
func PrepareDelivery() error {
	head, repo := os.Getenv("GITHUB_SHA"), os.Getenv("GITHUB_REPOSITORY")
	if os.Getenv("GITHUB_EVENT_NAME") != "workflow_dispatch" || os.Getenv("GITHUB_REF") != "refs/heads/main" || !sha.MatchString(head) {
		return fmt.Errorf("manual main dispatch required")
	}
	token := os.Getenv("APP_TOKEN")
	os.Unsetenv("APP_TOKEN")
	a, err := NewRemote(repo, token, "", "")
	if err != nil {
		return err
	}
	if got, err := git("rev-parse", "HEAD"); err != nil || got != head {
		return fmt.Errorf("dispatch source changed")
	}
	if _, err = git("ls-files", "--error-unmatch", "recipes/recipe.yml", "cosign.pub", "cliff.toml"); err != nil {
		return fmt.Errorf("missing Atomic release inputs: %w", err)
	}
	if status, err := git("status", "--porcelain", "--untracked-files=no"); err != nil || status != "" {
		return fmt.Errorf("dirty checkout")
	}
	version, changed, err := ReleaseVersion(false)
	if err != nil {
		return err
	}
	if !changed {
		return workflow.Output("changed", "false")
	}
	if err = a.VerifyAppToken(); err != nil {
		return err
	}
	remote := "https://github.com/" + repo + ".git"
	tag := "refs/tags/" + version
	refs, err := authenticatedGit(token, "ls-remote", remote, "refs/heads/main", tag)
	if err != nil {
		return err
	}
	if err = CheckRemote(refs, head); err != nil {
		return err
	}
	notes, err := cliff("--config", "cliff.toml", "--tag", version)
	if err != nil {
		return err
	}
	if err = ValidateNotes(notes, version); err != nil {
		return err
	}
	if info, err := os.Lstat("CHANGELOG.md"); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("expected a regular changelog")
	}
	if _, err = git("ls-files", "--error-unmatch", "CHANGELOG.md"); err != nil {
		return err
	}
	if err = os.WriteFile("CHANGELOG.md", []byte(notes+"\n"), 0644); err != nil {
		return err
	}
	identity := []string{"-c", "user.name=github-actions[bot]", "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com", "-c", "commit.gpgSign=false", "-c", "tag.gpgSign=false"}
	if _, err = git(append(identity, "commit", "-m", "chore(release): version "+version, "-m", "Record the changes to qualify and distribute from this annotated tag.", "--", "CHANGELOG.md")...); err != nil {
		return err
	}
	if _, err = git(append(identity, "tag", "-a", version, "-m", "Release "+version, "-m", "Source: "+head)...); err != nil {
		return err
	}
	if _, err = authenticatedGit(token, "push", "--atomic", "--force-with-lease=refs/heads/main:"+head, remote, "HEAD:refs/heads/main", tag+":"+tag); err != nil {
		return err
	}
	if err = workflow.Output("changed", "true"); err != nil {
		return err
	}
	return workflow.Output("tag", version)
}

// Delivery is revalidated independently by the registry and release writers.
type Delivery struct {
	Remote        *Remote
	Evidence      Evidence
	Index         []byte
	Target, Notes string
	Latest        bool
}

func VerifyDelivery(e Evidence) (Delivery, error) {
	var d Delivery
	parent, err := DeliveryTag(e.Version)
	if err != nil {
		return d, err
	}
	d.Target = os.Getenv("GITHUB_SHA")
	if e.SourceSHA != d.Target || parent == d.Target {
		return d, fmt.Errorf("must qualify the tagged checkout")
	}
	if err = ValidateBundle(e.Qualified, d.Target, e.Version, os.Getenv("GITHUB_RUN_ID"), os.Getenv("GITHUB_RUN_ATTEMPT")); err != nil {
		return d, err
	}
	repo, token := os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_TOKEN")
	d.Remote, err = NewRemote(repo, token, token, os.Getenv("GITHUB_ACTOR"))
	if err != nil {
		return d, err
	}
	d.Index, err = d.Remote.VerifyPublished(e)
	if err != nil {
		return d, err
	}
	refs, err := authenticatedGit(token, "ls-remote", "https://github.com/"+repo+".git", "refs/tags/*")
	if err != nil {
		return d, err
	}
	d.Latest, err = TagStatus(refs, e.Version, d.Target)
	if err != nil {
		return d, err
	}
	obj, err := git("rev-parse", "refs/tags/"+e.Version)
	if err != nil || !strings.Contains("\n"+refs+"\n", "\n"+obj+"\trefs/tags/"+e.Version+"\n") {
		return d, fmt.Errorf("remote tag changed")
	}
	notes, err := git("show", d.Target+":CHANGELOG.md")
	if err != nil {
		return d, err
	}
	d.Notes, err = ReleaseNotes(notes, e.Version)
	if err != nil {
		return d, err
	}
	d.Evidence = e
	d.Notes += fmt.Sprintf("\n\n[Qualification](https://github.com/%s/actions/runs/%s) · [Inventory](https://github.com/%s/releases/download/%s/release-evidence.json)", repo, e.Qualified.AMD64.RunID, repo, e.Version)
	_, err = d.Remote.CheckRelease(e, d.Target, d.Notes)
	return d, err
}
