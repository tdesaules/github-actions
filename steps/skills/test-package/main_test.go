package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOriginalCodec(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("the original archive codec requires Python 3")
	}
	codec, err := filepath.Abs("../package/archive.py")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	run := func(bin string, args ...string) []byte {
		t.Helper()
		out, err := exec.Command(bin, args...).Output()
		if err != nil {
			t.Fatalf("%s %v: %v", bin, args, err)
		}
		return out
	}
	run("git", "init", "-q")
	for _, name := range []string{"alpha", "beta"} {
		if err := os.Mkdir(name, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name+"/file with spaces", []byte(name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	run("git", "add", ".")
	run("git", "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	tree := string(run("git", "ls-tree", "-rz", "HEAD", "--", "alpha"))
	build := func(name string) []byte {
		run("python3", "-I", codec, name, "archive.tar.gz")
		data, err := os.ReadFile("archive.tar.gz")
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	data := build("alpha")
	if err := verify(data, tree); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, build("alpha")) || verify(build("beta"), tree) == nil {
		t.Fatal("unstable archive or wrong component accepted")
	}
}

func TestCorrupt(t *testing.T) {
	if verify([]byte("wrong"), "foo") == nil {
		t.Fatal("accepted corrupt data")
	}
}
