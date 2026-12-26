package main

import (
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		cmd := exec.Command("ruff", "--version")
		cmd.Stdout = os.Stdout
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}
	var paths []string
	if json.Unmarshal([]byte(os.Getenv("FILES")), &paths) != nil || len(paths) == 0 {
		log.Fatal("expected files")
	}
	for _, p := range paths {
		if !filepath.IsLocal(p) {
			log.Fatal("nonlocal input")
		}
	}
	cmd := exec.Command("ruff", append([]string{"check", "--no-cache", "--"}, paths...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		log.Fatal(e)
	}
}
