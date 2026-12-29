package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

type plan struct {
	Base, Version, Previous string
	Changed                 bool
}

var stable = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func git(auth, dir string, args ...string) (string, error) {
	bot := "agentic-release[bot]"
	if os.Getenv("SOURCE_REPOSITORY") != "" {
		bot = "source-release[bot]"
	}
	cmd := exec.Command("git", append([]string{"-c", "user.name=" + bot, "-c", "user.email=" + bot + "@users.noreply.github.com"}, args...)...)
	cmd.Dir = dir
	if auth != "" {
		cmd.Env = append(os.Environ(), "GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http.https://github.com/.extraheader",
			"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+auth)))
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

func prepare(dir, remote, token, sha string, p plan) error {
	if !p.Changed || p.Base != sha || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(sha) ||
		!stable.MatchString(p.Version) || (p.Previous != "" && !stable.MatchString(p.Previous)) {
		return errors.New("invalid or unchanged release plan")
	}
	head, err := git("", dir, "rev-parse", "HEAD")
	if err != nil || head != sha {
		return errors.New("checkout differs from dispatch")
	}
	tag := "refs/tags/" + p.Version
	refs, err := git(token, dir, "ls-remote", "--refs", remote, "refs/heads/main", tag)
	if err != nil || refs != sha+"\trefs/heads/main" {
		return errors.New("cannot verify main or tag already exists")
	}
	revs := "HEAD"
	if p.Previous != "" {
		revs = "refs/tags/" + p.Previous + "..HEAD"
	}
	notes, err := git("", dir, "log", "--format=- %s (%h)", revs, "--")
	if err != nil || notes == "" {
		return errors.New("missing release history")
	}
	// Use a clean index and a single generated file. Never stage build output.
	if _, err = git("", dir, "diff", "--quiet", "HEAD", "--"); err != nil {
		return errors.New("dirty checkout")
	}
	history := "# Changelog\n"
	if p.Previous != "" {
		history, err = git("", dir, "show", "HEAD:CHANGELOG.md")
		if err != nil || !strings.HasPrefix(history, "# Changelog\n") {
			return errors.New("missing versioned changelog")
		}
	}
	path := dir + "/CHANGELOG.md"
	if info, e := os.Lstat(path); e == nil && (!info.Mode().IsRegular() || p.Previous == "") {
		return errors.New("unexpected changelog")
	}
	body := fmt.Sprintf("# Changelog\n\n## %s\n\n%s\n%s", p.Version, notes, strings.TrimPrefix(history, "# Changelog\n"))
	if err = os.WriteFile(path, []byte(strings.TrimRight(body, "\n")+"\n"), 0644); err != nil {
		return err
	}
	if _, err = git("", dir, "add", "--", "CHANGELOG.md"); err != nil {
		return err
	}
	if _, err = git("", dir, "commit", "-m", "chore(release): version "+p.Version, "-m", "Record the source changes for tag qualification and distribution."); err != nil {
		return err
	}
	if _, err = git("", dir, "tag", "-a", p.Version, "-m", "Release "+p.Version+"\n\nSource: "+sha); err != nil {
		return err
	}
	_, err = git(token, dir, "push", "--atomic", remote, "HEAD:refs/heads/main", tag+":"+tag)
	return err
}

func supported(repo string) bool {
	if source := os.Getenv("SOURCE_REPOSITORY"); source != "" {
		return source == repo && regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9_][A-Za-z0-9_.-]*$`).MatchString(repo)
	}
	switch repo {
	case "tdesaules-agentic/agentic-runtime", "tdesaules-agentic/gondolin-image":
		return true
	}
	return false
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--tool-version" {
		fmt.Println("git-prepare-agentic 1")
		return
	}
	repo, token := os.Getenv("GITHUB_REPOSITORY"), os.Getenv("APP_TOKEN")
	os.Unsetenv("APP_TOKEN")
	if len(os.Args) != 1 || token == "" || os.Getenv("GITHUB_EVENT_NAME") != "workflow_dispatch" ||
		os.Getenv("GITHUB_REF") != "refs/heads/main" ||
		!supported(repo) {
		log.Fatal("requires an authorized main dispatch with an installation token")
	}
	var p plan
	data, err := os.ReadFile(".build/publication/release-plan.json")
	if err != nil || json.Unmarshal(data, &p) != nil {
		log.Fatal("missing or malformed release plan")
	}
	if err = prepare(".", "https://github.com/"+repo+".git", token, os.Getenv("GITHUB_SHA"), p); err != nil {
		log.Fatal(err)
	}
}
