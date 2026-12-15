package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-tests 1")
		return
	}
	// Execute once in check, on the selected checkout, not on each packaged
	// component's potentially older source revision.
	var results []map[string]any
	for _, args := range [][]string{
		{"-B", "tests/run.py"},
		{"-B", "-m", "unittest", "discover", "-s", "tests/integration", "-v"},
	} {
		cmd := exec.Command("python3", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		start := time.Now()
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
		results = append(results, map[string]any{
			"name": "python3 " + strings.Join(args, " "), "passed": true,
			"seconds": time.Since(start).Seconds(), "source": os.Getenv("GITHUB_SHA"),
		})
	}
	if os.Getenv("RECORD_RELEASE_TESTS") == "true" {
		data, err := json.Marshal(results)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile("repository-tests.json", data, 0644); err != nil {
			log.Fatal(err)
		}
	}
}
