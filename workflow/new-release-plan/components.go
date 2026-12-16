package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/tdesaules/github-actions/shared/catalog"
	"github.com/tdesaules/github-actions/shared/workflow"
)

type delta struct {
	Previous string `json:"previous"`
	Version  string `json:"version"`
	Notes    string `json:"notes"`
}

func bumpComponent(v string, level int) string {
	if level == 0 {
		return v
	}
	if v == "" {
		return "1.0.0"
	}
	var x, y, z int
	fmt.Sscanf(v, "%d.%d.%d", &x, &y, &z)
	if level == 3 {
		return fmt.Sprintf("%d.0.0", x+1)
	}
	if level == 2 {
		return fmt.Sprintf("%d.%d.0", x, y+1)
	}
	return fmt.Sprintf("%d.%d.%d", x, y, z+1)
}

func impacts(config, history string, paths []string, env []string) (int, string, error) {
	args := []string{"--config", config, history}
	for _, dir := range paths {
		args = append(args, "--include-path", dir+"/**")
	}
	cmd := exec.Command("git-cliff", append(args, "--context")...)
	cmd.Env = env
	cmd.Stderr = os.Stderr
	data, e := cmd.Output()
	if e != nil {
		return 0, "", e
	}
	var releases []struct {
		Commits []struct {
			Group, Message string
			Breaking       bool
			Merge          bool `json:"merge_commit"`
		}
	}
	if e = json.Unmarshal(data, &releases); e != nil {
		return 0, "", e
	}
	level := 0
	var notes []string
	for _, r := range releases {
		for _, c := range r.Commits {
			if c.Merge {
				continue
			}
			effect := map[string]int{"Fixed": 1, "Fixes": 1, "Performance": 1, "Added": 2, "Features": 2}[c.Group]
			if c.Breaking {
				effect = 3
			}
			if effect > 0 {
				level = max(level, effect)
				notes = append(notes, "- "+c.Message)
			}
		}
	}
	return level, strings.Join(notes, "\n"), nil
}

func componentPlan(previous, history string, env []string) (map[string]delta, string, error) {
	components, e := catalog.Components()
	if e != nil {
		return nil, "", e
	}
	changes := map[string]delta{}
	highest, _, e := impacts("cliff.toml", history, nil, env)
	if e != nil {
		return nil, "", e
	}
	seen := map[string]bool{}
	for _, c := range components {
		seen[c.Directory] = true
		version := c.Version
		prior, err := workflow.Git("show", previous+":"+c.Directory+"/CHANGELOG.md")
		if err != nil {
			prior = ""
		}
		if catalog.Version(prior) != version {
			return nil, "", fmt.Errorf("%s: versions belong to release preparation", c.Directory)
		}
		paths := []string{c.Directory}
		if c.Owner != c.Directory {
			paths = append(paths, c.Owner)
		}
		level, notes, err := impacts(c.Directory+"/cliff.toml", history, paths, env)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", c.Directory, err)
		}
		if version == "" {
			level = 2
			notes = "- Initial independent release of " + c.Name
		}
		highest = max(highest, level)
		if level > 0 {
			changes[c.Directory] = delta{version, bumpComponent(version, level), notes}
		}
	}
	if previous != "" {
		paths, err := workflow.Git("ls-tree", "-r", "--name-only", previous, "--", "steps", "composites")
		if err != nil {
			return nil, "", err
		}
		for _, path := range strings.Split(paths, "\n") {
			if dir, ok := strings.CutSuffix(path, "/cliff.toml"); ok && !seen[dir] {
				highest = 3
				changes[dir] = delta{Notes: "Removed"}
			}
		}
	}
	return changes, bumpComponent(previous, highest), nil
}
