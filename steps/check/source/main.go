package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

var conflict = regexp.MustCompile(`(?m)^(<<<<<<< |=======\r?$|>>>>>>> )`)

func check(b []byte) error {
	if bytes.Contains(b, []byte{0}) {
		return nil
	}
	if !utf8.Valid(b) || len(b) > 0 && b[len(b)-1] != '\n' || conflict.Match(b) || regexp.MustCompile(`(?m)[ \t]+\r?$`).Match(b) {
		return fmt.Errorf("invalid UTF-8, EOF, whitespace or conflict marker")
	}
	return nil
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("source 1")
		return
	}
	args := []string{"ls-files", "-z"}
	if b := os.Getenv("BEFORE"); b != "" {
		args = []string{"diff", "--name-only", "--diff-filter=ACMRT", "-z", b, "HEAD", "--"}
	}
	raw, e := exec.Command("git", args...).Output()
	if e != nil {
		log.Fatal(e)
	}
	for _, p := range bytes.Split(raw, []byte{0}) {
		if len(p) == 0 {
			continue
		}
		path := string(p)
		real, e := filepath.EvalSymlinks(path)
		if e != nil || !filepath.IsLocal(real) {
			log.Fatal("broken/escaping path: ", path)
		}
		b, e := os.ReadFile(path)
		if e != nil {
			log.Fatal(e)
		}
		// In unified diffs a single space is the required prefix of an
		// empty context line. Check the rest of the patch normally.
		if filepath.Ext(path) == ".patch" {
			b = regexp.MustCompile(`(?m)^ $`).ReplaceAll(b, nil)
		}
		if e = check(b); e != nil {
			log.Fatal(path, ": ", e)
		}
	}
}
