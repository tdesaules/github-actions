package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func git(args ...string) string {
	b, e := exec.Command("git", args...).Output()
	if e != nil {
		log.Fatalf("git %q: %v", args, e)
	}
	return strings.TrimSuffix(string(b), "\n")
}

var subject = regexp.MustCompile(`^(feat|fix|perf|build|chore|ci|docs|refactor|revert|style|test)\(([a-z0-9][a-z0-9-]*)\)!?: \S`)

func validate(text string, names map[string]bool) error {
	lines := strings.Split(text, "\n")
	m := subject.FindStringSubmatch(lines[0])
	if m == nil {
		return fmt.Errorf("expected type(scope): subject")
	}
	if len(lines) > 1 && strings.TrimSpace(lines[1]) != "" {
		return fmt.Errorf("missing blank line before body")
	}
	for _, l := range lines[1:] {
		if regexp.MustCompile(`(?i)^breaking[ -]change\s*:`).MatchString(l) && !regexp.MustCompile(`^BREAKING[ -]CHANGE: \S`).MatchString(l) {
			return fmt.Errorf("invalid breaking footer")
		}
	}
	if len(names) == 0 && strings.Contains("|actions|agents|ci|deps|docs|readme|release|repo|tests|", "|"+m[2]+"|") || len(names) == 1 && names[m[2]] || len(names) > 1 && m[2] == "skills" {
		return nil
	}
	return fmt.Errorf("scope %s does not match %v", m[2], names)
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("commit-messages 1")
		return
	}
	base := os.Getenv("BEFORE")
	if !regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`).MatchString(base) {
		log.Fatal("invalid base")
	}
	for _, sha := range strings.Fields(git("rev-list", "--no-merges", base+"..HEAD")) {
		text := git("show", "-s", "--format=%B", sha)
		title := strings.Split(text, "\n")[0]
		if strings.HasPrefix(title, "chore(release): version ") || title == "chore(release): prepare 1.0.0" {
			v := strings.TrimPrefix(strings.TrimPrefix(title, "chore(release): version "), "chore(release): prepare ")
			if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(v) || git("rev-parse", "refs/tags/"+v+"^{commit}") != sha {
				log.Fatal("invalid release commit")
			}
			continue
		}
		names := map[string]bool{}
		for _, p := range strings.Split(git("diff-tree", "--root", "--no-commit-id", "--no-renames", "-r", "-z", "--name-only", sha), "\x00") {
			n, _, ok := strings.Cut(p, "/")
			if !ok {
				continue
			}
			for _, ref := range []string{sha, sha + "^"} {
				if exec.Command("git", "cat-file", "-e", ref+":"+n+"/SKILL.md").Run() == nil {
					names[n] = true
					break
				}
			}
		}
		if err := validate(text, names); err != nil {
			log.Fatal(sha, ": ", err)
		}
	}
}
