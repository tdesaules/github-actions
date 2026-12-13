// Calculate component versions from git-cliff and stage only generated notes and metadata.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

var semver = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var version = regexp.MustCompile(`(?m)^  version: "([0-9.]+)"$`)

func command(bin string, args ...string) string {
	c := exec.Command(bin, args...)
	c.Stderr = os.Stderr
	b, e := c.Output()
	if e != nil {
		log.Fatal(bin, e)
	}
	return strings.TrimSpace(string(b))
}
func git(args ...string) string { return command("git", args...) }

type change struct {
	ID, Scope, Group, Message string
	Breaking                  bool
	Merge                     bool `json:"merge_commit"`
}

func context(args ...string) []change {
	var releases []struct{ Commits []change }
	if err := json.Unmarshal([]byte(command("git-cliff", append(args, "--context")...)), &releases); err != nil {
		log.Fatal(err)
	}
	var result []change
	for _, release := range releases {
		for _, c := range release.Commits {
			if !c.Merge {
				result = append(result, c)
			}
		}
	}
	return result
}

func levelOf(c change) int {
	switch {
	case c.Breaking:
		return 3
	case c.Group == "Added":
		return 2
	case c.Group == "Fixed" || c.Group == "Changed":
		return 1
	}
	return 0
}

func impact(name string, c change) (int, error) {
	// git-cliff already limited this commit to paths inside name/.
	if c.Scope != name && c.Scope != "skills" {
		return 0, fmt.Errorf("%s: scope %q does not match component %q", c.ID, c.Scope, name)
	}
	return levelOf(c), nil
}

// The root config sees the complete range. Component commits (including
// coupled skills edits) already contribute via their own version deltas.
func repositoryChanges(entries []change) (int, []string) {
	highest := 0
	var changes []string
	for _, c := range entries {
		switch c.Scope {
		case "actions", "agents", "ci", "deps", "docs", "readme", "release", "repo", "tests":
		default:
			continue
		}
		level := levelOf(c)
		if level == 0 {
			continue
		}
		kind := map[string]string{"Fixed": "fix", "Added": "feat", "Changed": "change"}[c.Group]
		message := c.Message
		if c.Breaking {
			kind, message = "change", "**Breaking:** "+message
		}
		highest = max(highest, level)
		changes = append(changes, fmt.Sprintf("%s: **%s** — %s", kind, c.Scope, message))
	}
	return highest, changes
}

func bump(v string, level int) string {
	var x, y, z int
	if _, e := fmt.Sscanf(v, "%d.%d.%d", &x, &y, &z); e != nil {
		log.Fatal(e)
	}
	switch level {
	case 3:
		return fmt.Sprintf("%d.0.0", x+1)
	case 2:
		return fmt.Sprintf("%d.%d.0", x, y+1)
	}
	return fmt.Sprintf("%d.%d.%d", x, y, z+1)
}
func write(p, text string) {
	if e := os.WriteFile(p, []byte(text), 0644); e != nil {
		log.Fatal(e)
	}
	git("add", "--", p)
}
func notes(dir, v, body string) {
	p := dir + "CHANGELOG.md"
	b, e := os.ReadFile(p)
	marker := "# Changelog\n\n## Unreleased"
	if e != nil || !strings.HasPrefix(string(b), marker) || body == "" {
		log.Fatal("missing changelog: ", p)
	}
	history := strings.TrimSpace(string(b)[len(marker):])
	if history != "" {
		history = "\n\n" + history
	}
	write(p, marker+"\n\n## "+v+" - "+time.Now().UTC().Format(time.DateOnly)+"\n\n"+body+history+"\n")
}
func versions(ref string) map[string]string {
	result := map[string]string{}
	if ref == "" {
		return result
	}
	for _, p := range strings.Split(git("ls-tree", "-r", "--name-only", ref), "\n") {
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/SKILL.md$`).MatchString(p) {
			continue
		}
		m := version.FindStringSubmatch(strings.SplitN(git("show", ref+":"+p), "\n---", 2)[0])
		if m == nil || !semver.MatchString(m[1]) {
			log.Fatal("invalid version: ", p)
		}
		result[strings.TrimSuffix(p, "/SKILL.md")] = m[1]
	}
	return result
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-prepare 1")
		return
	}
	if os.Getenv("GITHUB_EVENT_NAME") != "workflow_dispatch" || os.Getenv("GITHUB_REF") != "refs/heads/main" || git("rev-parse", "HEAD") != os.Getenv("GITHUB_SHA") || git("status", "--porcelain") != "" {
		log.Fatal("dispatch from clean main only")
	}
	base := ""
	for _, s := range strings.Fields(git("tag", "--merged", "HEAD", "--sort=-version:refname")) {
		if semver.MatchString(s) {
			base = s
			break
		}
	}
	old, current := versions(base), versions("HEAD")
	if len(current) == 0 {
		log.Fatal("no skills")
	}
	highest := 0
	changes := []string{}
	if base != "" {
		highest, changes = repositoryChanges(context("--config", "cliff.toml", base+"..HEAD"))
	}
	for n, v := range current {
		config := n + "/cliff.toml"
		prior := old[n]
		if prior == "" && v != "0.1.0" || prior != "" && v != prior {
			log.Fatal("manual version change: ", n)
		}
		target, level, body := "1.0.0", 2, ""
		if prior == "" {
			prior = "new"
			body = command("git-cliff", "--config", config, "HEAD..HEAD", "--with-commit", "feat: introduce "+n)
		} else {
			args := []string{"--config", config, "--include-path", n + "/**", base + "..HEAD"}
			level = 0
			for _, c := range context(args...) {
				bumpLevel, err := impact(n, c)
				if err != nil {
					log.Fatal(err)
				}
				level = max(level, bumpLevel)
			}
			if level == 0 {
				continue
			}
			target = bump(v, level)
			body = command("git-cliff", args...)
		}
		p := n + "/SKILL.md"
		b, e := os.ReadFile(p)
		if e != nil {
			log.Fatal(e)
		}
		write(p, strings.Replace(string(b), `  version: "`+v+`"`, `  version: "`+target+`"`, 1))
		notes(n+"/", target, body)
		highest = max(highest, level)
		changes = append(changes, fmt.Sprintf("%s: **%s** %s → %s", []string{"", "fix", "feat", "change"}[level], n, prior, target))
	}
	for n, v := range old {
		if current[n] == "" {
			highest = 3
			changes = append(changes, fmt.Sprintf("remove: **%s** (previously %s)", n, v))
		}
	}
	if highest == 0 {
		fmt.Println("No releasable changes")
		return
	}
	sort.Strings(changes)
	args := []string{"--config", "cliff.toml", "HEAD..HEAD"}
	for _, msg := range changes {
		args = append(args, "--with-commit", msg)
	}
	body := command("git-cliff", args...)
	tag := "1.0.0"
	if base != "" {
		tag = bump(base, highest)
		body += "\n\n[Full changelog](https://github.com/" + os.Getenv("GITHUB_REPOSITORY") + "/compare/" + base + "..." + tag + ")"
	}
	notes("", tag, body)
	f, e := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	fmt.Fprintln(f, "tag="+tag)
}
