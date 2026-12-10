package main

import (
	"github.com/tdesaules/github-actions/shared/rustgtk"
	"os"
)

func run() error {
	v, e := rustgtk.Flags("lint")
	if e != nil {
		return e
	}
	if e = rustgtk.Paths(&v); e != nil {
		return e
	}
	target, e := os.MkdirTemp("", "cargo-target-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(target)
	for _, args := range [][]string{{"fmt", "--all", "--", "--check"}, {"clippy", "--all-targets", "--locked", "--", "-D", "warnings"}} {
		if e = rustgtk.Run("", []string{"CARGO_TARGET_DIR=" + target}, "cargo", args...); e != nil {
			break
		}
	}
	if err := rustgtk.JSON(v.Output, map[string]bool{"passed": e == nil}); err != nil {
		return err
	}
	return e
}
func main() { rustgtk.MainVersion("lint/rust 1", run) }
