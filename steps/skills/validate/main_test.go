package main

import (
	"os"
	"os/exec"
	"testing"
)

func TestInvalidInput(t *testing.T) {
	if os.Getenv("STEP_CHILD") == "1" {
		main()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestInvalidInput$")
	cmd.Env = append(os.Environ(), "STEP_CHILD=1", "FILES=[\"../outside\"]", "NAME=../outside")
	cmd.Dir = t.TempDir()
	if err := cmd.Run(); err == nil {
		t.Fatal("accepted invalid workspace")
	}
}
