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
	cmd := exec.Command("python3", "-B", "-m", "unittest", "discover", "-s", "skill/scripts")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		log.Fatal(e)
	}
}
