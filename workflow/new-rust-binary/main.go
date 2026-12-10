package main

import (
	"github.com/tdesaules/github-actions/shared/rustgtk"
	"github.com/tdesaules/github-actions/shared/workflow"
	"os"
	"path/filepath"
	"strings"
)

func build(v rustgtk.Inputs) error {
	if e := rustgtk.Identity(v); e != nil {
		return e
	}
	if e := rustgtk.Source(v.SourceSHA); e != nil {
		return e
	}
	stamp, e := workflow.Git("show", "-s", "--format=%ct", v.SourceSHA)
	if e != nil {
		return e
	}
	if e = rustgtk.LoadComponent(); e != nil {
		return e
	}
	if e = os.MkdirAll(v.Output, 0755); e != nil {
		return e
	}
	target, e := os.MkdirTemp(v.Output, "rust-gtk-build-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(target)
	env := []string{"NIRI_TONIC_RELEASE_VERSION=" + v.Version, "SOURCE_DATE_EPOCH=" + strings.TrimSpace(stamp), "CARGO_TARGET_DIR=" + target}
	if e = rustgtk.Run("", env, "cargo", "build", "--release", "--locked", "-j2", "--bin", rustgtk.Component); e != nil {
		return e
	}
	if e = rustgtk.Source(v.SourceSHA); e != nil {
		return e
	}
	return os.Rename(filepath.Join(target, "release", rustgtk.Component), filepath.Join(v.Output, rustgtk.Component))
}
func run() error {
	v, e := rustgtk.Flags("build")
	if e != nil {
		return e
	}
	if e = rustgtk.Paths(&v); e != nil {
		return e
	}
	return build(v)
}
func main() { rustgtk.MainVersion("workflow/new-rust-binary 1", run) }
