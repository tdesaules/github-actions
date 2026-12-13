package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("json 1")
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
		b, e := os.ReadFile(p)
		if e != nil || !json.Valid(b) {
			log.Fatal("invalid JSON: ", p)
		}
	}
}
