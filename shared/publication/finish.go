package publication

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tdesaules/github-actions/shared/catalog"
)

func Finish(directory string) error {
	state, err := Load(directory)
	if err != nil {
		return err
	}
	if state.Image != "" {
		return fmt.Errorf("catalogue finalization requires aggregated publication")
	}
	var plan ReleasePlan
	if err = catalog.Read(filepath.Join(directory, "release-plan.json"), &plan); err != nil {
		return err
	}
	if !Stable.MatchString(plan.Version) || plan.Version != state.Version || plan.Base != state.Revision {
		return fmt.Errorf("release plan and publication differ")
	}
	for _, image := range state.Images {
		if !image.Published {
			return fmt.Errorf("all images require verified publication")
		}
	}
	token := os.Getenv("INPUT_TOKEN")
	if token == "" {
		return fmt.Errorf("release App token is required")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	env := append(os.Environ(), "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0="+root, "GIT_CONFIG_KEY_1=http.https://github.com/.extraheader", "GIT_CONFIG_VALUE_1=AUTHORIZATION: basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token)))
	git := func(args ...string) ([]byte, error) {
		cmd := exec.Command("git", args...)
		cmd.Env = env
		cmd.Stderr = os.Stderr
		return cmd.Output()
	}
	remote, err := git("ls-remote", "origin", "refs/heads/main")
	if err != nil {
		return err
	}
	fields := strings.Fields(string(remote))
	if len(fields) != 2 || fields[0] != plan.Base {
		return fmt.Errorf("main advanced; refusing release push")
	}
	tag, err := git("ls-remote", "origin", "refs/tags/"+plan.Version)
	if err != nil {
		return err
	}
	if len(tag) != 0 {
		return fmt.Errorf("release tag already exists; never move tags")
	}
	status, err := git("status", "--porcelain")
	if err != nil {
		return err
	}
	if len(status) != 0 {
		return fmt.Errorf("release checkout must be clean")
	}
	owners, err := catalog.Discover()
	if err != nil {
		return err
	}
	paths := []string{}
	if plan.Components != nil {
		components, e := catalog.Components()
		if e != nil {
			return e
		}
		for _, c := range components {
			change, selected := plan.Components[c.Directory]
			if c.Image != "" {
				next := state.Images[c.Image]
				if next == nil {
					return fmt.Errorf("missing image %s", c.Image)
				}
				// A changed shared build input can advance an image without
				// a direct component commit. Do not silently retag old bytes.
				var old string
				for _, owner := range owners {
					if owner.Name == c.Image {
						old = owner.Reference
					}
				}
				if !selected && old != next.Reference {
					var x, y, z int
					if _, err := fmt.Sscanf(c.Version, "%d.%d.%d", &x, &y, &z); err != nil {
						return err
					}
					change.Previous = c.Version
					change.Version = fmt.Sprintf("%d.%d.%d", x, y, z+1)
					change.Notes = "- Updated shared build inputs"
					plan.Components[c.Directory] = change
					selected = true
				}
			}
			if !selected {
				continue
			}
			if change.Previous != c.Version || !Stable.MatchString(change.Version) || change.Notes == "" {
				return fmt.Errorf("invalid release delta for %s", c.Directory)
			}
			path := c.Directory + "/CHANGELOG.md"
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			const header = "# Changelog\n\n## Unreleased\n"
			section := fmt.Sprintf("\n## %s - %s\n\n%s\n", change.Version, time.Now().UTC().Format(time.DateOnly), change.Notes)
			if err = os.WriteFile(path, []byte(header+section+strings.TrimPrefix(string(data), header)), 0644); err != nil {
				return err
			}
			paths = append(paths, path)
		}
	}
	for _, owner := range owners {
		path := filepath.Join(owner.Directory, "action.yml")
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		updated := catalog.ImageLine.ReplaceAllStringFunc(string(data), func(line string) string {
			match := catalog.ImageLine.FindStringSubmatch(line)
			return strings.Replace(line, match[1], state.Images[owner.Name].Reference, 1)
		})
		if owner.Reference == "" {
			if !catalog.Pinned.MatchString(state.Images[owner.Name].Reference) {
				return fmt.Errorf("%s: source bootstrap requires a published digest", owner.Name)
			}
			updated = strings.Replace(updated, "  image: Dockerfile\n", "  image: Containerfile\n", 1)
			updated = strings.Replace(updated, "  image: Containerfile\n", "  image: docker://"+state.Images[owner.Name].Reference+"\n", 1)
		}
		if err = os.WriteFile(path, []byte(updated), 0644); err != nil {
			return err
		}
		paths = append(paths, path)
		if plan.Components != nil && !strings.HasPrefix(owner.Directory, "steps/") {
			alias := "steps/" + path
			if err = os.WriteFile(alias, []byte(updated), 0644); err != nil {
				return err
			}
			paths = append(paths, alias)
		}
		if plan.Components != nil && strings.HasPrefix(owner.Directory, "steps/") {
			alias := strings.TrimPrefix(path, "steps/")
			if _, err := os.Stat(alias); err == nil {
				if err = os.WriteFile(alias, []byte(updated), 0644); err != nil {
					return err
				}
				paths = append(paths, alias)
			}
		}
	}
	patch, err := git(append([]string{"diff", "--"}, paths...)...)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(directory, "action-digests.patch"), patch, 0644); err != nil {
		return err
	}
	home, err := os.MkdirTemp("", "release-cliff-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	config := filepath.Join(home, ".gitconfig")
	if _, err = git("config", "--file", config, "--add", "safe.directory", root); err != nil {
		return err
	}
	cliff := exec.Command("git-cliff", "--config", "cliff.toml", "--tag", plan.Version)
	cliff.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_GLOBAL="+config)
	cliff.Stderr = os.Stderr
	notes, err := cliff.Output()
	if err != nil {
		return err
	}
	if plan.Components != nil {
		var rows []string
		for dir, c := range plan.Components {
			from, to := c.Previous, c.Version
			if from == "" {
				from = "new"
			}
			if to == "" {
				to = "removed"
			}
			rows = append(rows, fmt.Sprintf("- **%s** %s → %s", dir, from, to))
		}
		sort.Strings(rows)
		if len(rows) > 0 {
			header := "## " + plan.Version + "\n"
			if !strings.Contains(string(notes), header) {
				return fmt.Errorf("missing global release heading")
			}
			notes = []byte(strings.Replace(string(notes), header, header+"\n### Components\n\n"+strings.Join(rows, "\n")+"\n\n### Changes\n", 1))
		}
	}
	if err = os.WriteFile("CHANGELOG.md", append([]byte(strings.TrimSpace(string(notes))), '\n'), 0644); err != nil {
		return err
	}
	if _, err = git(append([]string{"add", "CHANGELOG.md"}, paths...)...); err != nil {
		return err
	}
	if _, err = git("-c", "user.name=github-actions[bot]", "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com", "commit", "-m", "chore(release): version "+plan.Version, "-m", "Bind qualified component versions and their immutable digests to one catalog revision."); err != nil {
		return err
	}
	if _, err = git("-c", "user.name=github-actions[bot]", "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com", "tag", "-a", plan.Version, "-m", "Catalog "+plan.Version); err != nil {
		return err
	}
	_, err = git("push", "--atomic", "origin", "HEAD:refs/heads/main", "refs/tags/"+plan.Version)
	return err
}
