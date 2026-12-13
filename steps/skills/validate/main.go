package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-validate 1")
		return
	}
	n := os.Getenv("NAME")
	if n != "" && !regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`).MatchString(n) {
		log.Fatal("invalid skill name")
	}
	cmd := exec.Command("python3", "-B", "/opt/validate.py", "--name", n, ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		log.Fatal(e)
	}
}
