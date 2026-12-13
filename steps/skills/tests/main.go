package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-tests 1")
		return
	}
	// Execute once in check, on the selected checkout, not on each packaged
	// component's potentially older source revision.
	for _, args := range [][]string{
		{"-B", "tests/run.py"},
		{"-B", "-m", "unittest", "discover", "-s", "tests/integration", "-v"},
	} {
		cmd := exec.Command("python3", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
	}
}
