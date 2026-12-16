// Use the original tarfile codec so retries reproduce the first catalog releases byte for byte.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func valid(n, v string) bool {
	return regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`).MatchString(n) && regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(v)
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("package 1")
		return
	}
	n, v := os.Getenv("NAME"), os.Getenv("VERSION")
	if !valid(n, v) {
		log.Fatal("invalid package identity")
	}
	b, e := exec.Command("git", "rev-parse", "HEAD").Output()
	if e != nil || strings.TrimSpace(string(b)) != os.Getenv("SOURCE") {
		log.Fatal("wrong source")
	}
	if e = os.Mkdir("packages", 0755); e != nil {
		log.Fatal(e)
	}
	dir := os.Getenv("COMPOSITE_PATH")
	if dir == "" {
		dir = n
	} else if !regexp.MustCompile(`^composites/[a-z0-9-]+(/[a-z0-9-]+)?$`).MatchString(dir) || strings.ReplaceAll(dir, "/", "-") != "composites-"+n {
		log.Fatal("invalid composite source")
	}
	p := "packages/" + n + "-" + v + ".tar.gz"
	cmd := exec.Command("python3", "-I", "/opt/archive.py", dir, p)
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		log.Fatal(e)
	}
	r, _ := json.Marshal(map[string]any{"name": n, "version": v, "source": os.Getenv("SOURCE"), "tested": false})
	if e = os.WriteFile("packages/receipt.json", r, 0644); e != nil {
		log.Fatal(e)
	}
}
