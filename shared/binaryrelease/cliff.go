package binaryrelease

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// git-cliff uses libgit2, which does not inherit git's per-command -c options.
// Scope ownership trust to this checkout in a private, temporary Git home. This
// also works for a read-only root-owned fixture after dropping to the runner UID.
func runCliff(args ...string) ([]byte, error) {
	cwd, e := os.Getwd()
	if e != nil {
		return nil, e
	}
	home, e := os.MkdirTemp("", "binary-cliff-home-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(home)
	config := filepath.Join(home, ".gitconfig")
	if _, e = Git("config", "--file", config, "--add", "safe.directory", cwd); e != nil {
		return nil, fmt.Errorf("cannot configure scoped git-cliff trust")
	}
	// The released git-cliff/libgit2 cannot open SHA-256 repositories. Feed it an
	// ephemeral SHA-1 history only for notes and version calculation. Receipts,
	// tag validation, pushes and release identity always use the original repo.
	format, e := Git("rev-parse", "--show-object-format")
	if e != nil {
		return nil, e
	}
	repo := cwd
	if format == "sha256" {
		repo = filepath.Join(home, "cliff-history")
		if e = projectCliffHistory(repo); e != nil {
			return nil, e
		}
		args = append([]string{}, args...)
		for i := 1; i < len(args); i++ {
			if args[i-1] == "--config" || args[i-1] == "--output" {
				args[i], e = filepath.Abs(args[i])
				if e != nil {
					return nil, e
				}
			}
		}
	}
	cmd := exec.Command("git-cliff", args...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+home, "GIT_CONFIG_GLOBAL="+config)
	return cmd.Output()
}

func projectCliffHistory(dest string) error {
	if _, err := Git("init", "--quiet", "--object-format=sha1", "-b", "cliff", dest); err != nil {
		return err
	}
	ref, err := Git("rev-parse", "--symbolic-full-name", "HEAD")
	if err != nil {
		return err
	}
	refs, err := Git("tag", "--merged", "HEAD")
	if err != nil {
		return err
	}
	args := []string{"fast-export", "--signed-tags=strip", "--refspec=" + ref + ":refs/heads/cliff", "HEAD"}
	for _, tag := range strings.Split(refs, "\n") {
		if stable.MatchString(tag) {
			args = append(args, "refs/tags/"+tag)
		}
	}
	export := gitCommand(args...)
	pipe, err := export.StdoutPipe()
	if err != nil {
		return err
	}
	defer pipe.Close()
	load := exec.Command("git", "-C", dest, "fast-import", "--quiet")
	load.Stdin = pipe
	if err = export.Start(); err != nil {
		return err
	}
	loadErr := load.Run()
	pipe.Close()
	exportErr := export.Wait()
	if loadErr != nil || exportErr != nil {
		return fmt.Errorf("cannot project release history: import=%v export=%v", loadErr, exportErr)
	}
	return nil
}
