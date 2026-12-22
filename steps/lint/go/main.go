package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"log"
	"os"
	"path/filepath"
	"runtime"
)

func check(input string) error {
	var paths []string
	if json.Unmarshal([]byte(input), &paths) != nil || len(paths) == 0 {
		return fmt.Errorf("expected a nonempty JSON list of Go files")
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer root.Close()
	for _, path := range paths {
		if !filepath.IsLocal(path) || filepath.Ext(path) != ".go" {
			return fmt.Errorf("invalid Go path: %q", path)
		}
		source, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		formatted, err := format.Source(source)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !bytes.Equal(source, formatted) {
			return fmt.Errorf("%s: run gofmt", path)
		}
	}
	return nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("gofmt", runtime.Version())
		return
	}
	if err := check(os.Getenv("FILES")); err != nil {
		log.Fatal(err)
	}
}
