package main

import (
	"os"
	"testing"
)

func TestAtomicPreparation(t *testing.T) {
	dir, remote := t.TempDir(), t.TempDir()
	run := func(where string, args ...string) string {
		t.Helper()
		out, err := git("", where, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	run(remote, "init", "--bare", "-b", "main")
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
	if err := os.WriteFile(remote+"/hooks/update", []byte("#!/bin/sh\ncase \"$1\" in refs/tags/*) exit 1;; esac\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := prepare(dir, remote, "", sha, p); err == nil || run(remote, "rev-parse", "main") != sha {
		t.Fatal("partial publication")
	}
}
