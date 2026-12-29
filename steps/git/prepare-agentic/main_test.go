package main

import (
	"os"
	"testing"
)

func TestAllowedProjects(t *testing.T) {
	for _, repo := range []string{"agentic-runtime", "gondolin-image"} {
		if !supported("tdesaules-agentic/"+repo) || supported("another/"+repo) {
			t.Fatal(repo)
		}
	}
	if supported("example/project") {
		t.Fatal("unexpected project")
	}
	t.Setenv("SOURCE_REPOSITORY", "example/project")
	if !supported("example/project") || supported("example/other") || supported("tdesaules-agentic/agentic-runtime") {
		t.Fatal("source preparation escaped its caller")
	}
}

func TestAtomicPreparation(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir, remote := t.TempDir(), t.TempDir()
	run := func(where string, args ...string) string {
		t.Helper()
		out, err := git("", where, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// Match the CI image, which ships Git without repository templates.
	run(remote, "init", "--bare", "--template=", "-b", "main")
	run(dir, "init", "-b", "main")
	run(dir, "commit", "--allow-empty", "-m", "feat(guest): build")
	run(dir, "push", remote, "main")
	sha := run(dir, "rev-parse", "HEAD")
	p := plan{Base: sha, Version: "0.1.0", Changed: true}
	if err := prepare(dir, remote, "", "wrong", p); err == nil {
		t.Fatal("accepted stale plan")
	}
	if err := prepare(dir, remote, "", sha, p); err != nil {
		t.Fatal(err)
	}
	if run(remote, "cat-file", "-t", p.Version) != "tag" || run(remote, "rev-parse", p.Version+"^{}") != run(remote, "rev-parse", "main") {
		t.Fatal("missing annotated release")
	}
	run(dir, "commit", "--allow-empty", "-m", "fix(guest): boot")
	run(dir, "push", remote, "main")
	sha = run(dir, "rev-parse", "HEAD")
	p.Base = sha
	if err := prepare(dir, remote, "", sha, p); err == nil {
		t.Fatal("accepted existing tag")
	}
	p.Previous, p.Version = p.Version, "0.1.1"
	if err := os.MkdirAll(remote+"/hooks", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(remote+"/hooks/update", []byte("#!/bin/sh\ncase \"$1\" in refs/tags/*) exit 1;; esac\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := prepare(dir, remote, "", sha, p); err == nil {
		t.Fatal("expected the remote to reject the release")
	}
	if run(remote, "rev-parse", "main") != sha || run(remote, "tag", "--list", p.Version) != "" {
		t.Fatal("partial publication")
	}
}
