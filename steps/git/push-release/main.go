package main

import (
	"encoding/base64"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

func git(args ...string) string {
	c := exec.Command("git", args...)
	c.Stderr = os.Stderr
	b, e := c.Output()
	if e != nil {
		log.Fatal(e)
	}
	return strings.TrimSpace(string(b))
}
func valid(ref, tag string) bool {
	return ref == "refs/heads/main" && regexp.MustCompile(`^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$`).MatchString(tag)
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("push-release 1")
		return
	}
	tag, token := os.Getenv("TAG"), os.Getenv("APP_TOKEN")
	os.Unsetenv("APP_TOKEN")
	sha := os.Getenv("GITHUB_SHA")
	if !valid(os.Getenv("GITHUB_REF"), tag) || os.Getenv("GITHUB_EVENT_NAME") != "workflow_dispatch" || token == "" || git("rev-parse", "HEAD") != sha {
		log.Fatal("invalid dispatch")
	}
	git("diff", "--cached", "--check")
	git("-c", "user.name=skills-release[bot]", "-c", "user.email=skills-release[bot]@users.noreply.github.com", "commit", "-m", "chore(release): version "+tag, "-m", "Bind versioned skill sources and release notes to one reproducible catalog revision.")
	git("-c", "user.name=skills-release[bot]", "-c", "user.email=skills-release[bot]@users.noreply.github.com", "tag", "-a", tag, "-m", "Skills "+tag)
	os.Setenv("GIT_CONFIG_COUNT", "1")
	os.Setenv("GIT_CONFIG_KEY_0", "http.https://github.com/.extraheader")
	os.Setenv("GIT_CONFIG_VALUE_0", "AUTHORIZATION: basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token)))
	if git("ls-remote", "origin", "refs/heads/main") != sha+"\trefs/heads/main" || git("ls-remote", "origin", "refs/tags/"+tag) != "" {
		log.Fatal("main or tag changed")
	}
	git("push", "--atomic", "origin", "HEAD:refs/heads/main", "refs/tags/"+tag)
}
