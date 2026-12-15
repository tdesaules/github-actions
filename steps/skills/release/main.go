package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/tdesaules/github-actions/shared/binaryrelease"
)

type release struct {
	ID  int
	Tag string `json:"tag_name"`
	URL string `json:"html_url"`
}

func api(method, path string, data []byte) release {
	req, e := http.NewRequest(method, "https://api.github.com/repos/"+os.Getenv("GITHUB_REPOSITORY")+"/releases"+path, bytes.NewReader(data))
	if e != nil {
		log.Fatal(e)
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("GH_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 30 * time.Second}
	resp, e := client.Do(req)
	if e != nil {
		log.Fatal(e)
	}
	defer resp.Body.Close()
	var r release
	if resp.StatusCode == 404 && method == "GET" {
		return r
	}
	if resp.StatusCode/100 != 2 {
		log.Fatal(resp.Status)
	}
	if e = json.NewDecoder(resp.Body).Decode(&r); e != nil {
		log.Fatal(e)
	}
	return r
}
func git(args ...string) string {
	b, e := exec.Command("git", args...).Output()
	if e != nil {
		log.Fatal(e)
	}
	return strings.TrimSpace(string(b))
}
func latest(tag, last string) bool {
	if last == "" || last == tag {
		return true
	}
	v := strings.Split(last, ".")
	if len(v) != 3 {
		return false
	}
	for i, x := range strings.Split(tag, ".") {
		if x != v[i] {
			return len(x) > len(v[i]) || len(x) == len(v[i]) && x > v[i]
		}
	}
	return true
}
func previousVersions() (string, map[string]string) {
	stable := regexp.MustCompile(`^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$`)
	version := regexp.MustCompile(`(?m)^  version: "([0-9.]+)"$`)
	result := map[string]string{}
	for _, tag := range strings.Fields(git("tag", "--merged", "HEAD^", "--sort=-version:refname")) {
		if !stable.MatchString(tag) {
			continue
		}
		ref := "refs/tags/" + tag
		for _, path := range strings.Split(git("ls-tree", "-r", "--name-only", ref), "\n") {
			name, file, _ := strings.Cut(path, "/")
			if file != "SKILL.md" {
				continue
			}
			header, _, _ := strings.Cut(git("show", ref+":"+path), "\n---")
			m := version.FindStringSubmatch(header)
			if m == nil || !stable.MatchString(m[1]) {
				log.Fatalf("invalid version in %s:%s", tag, path)
			}
			result[name] = m[1]
		}
		return tag, result
	}
	return "", result
}

func inventory(base string, prior, current, refs map[string]string) string {
	var text strings.Builder
	text.WriteString("\n\n### Skills\n\n")
	if base != "" {
		fmt.Fprintf(&text, "Compared with Git tag `%s`.\n\n", base)
	}
	text.WriteString("| Skill | Change | Previous | Current | OCI reference |\n| --- | --- | --- | --- | --- |\n")
	var keys []string
	for name := range current {
		keys = append(keys, name)
	}
	for name := range prior {
		if _, ok := current[name]; !ok {
			keys = append(keys, name)
		}
	}
	sort.Strings(keys)
	for _, name := range keys {
		before, after := prior[name], current[name]
		status, ref := "Updated", "`"+refs[name]+"`"
		switch {
		case before == "":
			status, before = "Added", "—"
		case after == "":
			status, after, ref = "Removed", "—", "—"
		case before == after:
			status = "Unchanged"
		}
		fmt.Fprintf(&text, "| %s | %s | %s | %s | %s |\n", name, status, before, after, ref)
	}
	return text.String()
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("skills-release 1")
		return
	}
	tag, target := os.Getenv("TAG"), os.Getenv("TARGET")
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) || git("rev-parse", "HEAD") != target {
		log.Fatal("invalid target")
	}
	var versions, refs map[string]string
	if json.Unmarshal([]byte(os.Getenv("VERSIONS")), &versions) != nil || json.Unmarshal([]byte(os.Getenv("REFERENCES")), &refs) != nil || len(versions) == 0 || len(refs) != len(versions) {
		log.Fatal("incomplete inventory")
	}
	_, notes, ok := strings.Cut(git("show", "HEAD:CHANGELOG.md"), "\n## "+tag+" - ")
	if !ok {
		log.Fatal("missing changelog")
	}
	_, notes, _ = strings.Cut(notes, "\n")
	notes, _, _ = strings.Cut(notes, "\n## ")
	for n := range versions {
		if !strings.HasPrefix(refs[n], "ghcr.io/"+strings.ToLower(os.Getenv("GITHUB_REPOSITORY"))+"/"+n+"@sha256:") {
			log.Fatal("missing reference: ", n)
		}
	}
	base, prior := previousVersions()
	notes = strings.TrimSpace(notes) + inventory(base, prior, versions, refs)
	if git("ls-remote", "origin", "refs/tags/"+tag+"^{}") != target+"\trefs/tags/"+tag+"^{}" {
		log.Fatal("remote tag changed")
	}
	old := api("GET", "/tags/"+tag, nil)
	last := api("GET", "/latest", nil)
	body, _ := json.Marshal(map[string]string{"tag_name": tag, "name": tag, "body": notes, "make_latest": fmt.Sprint(latest(tag, last.Tag))})
	method, path := "POST", ""
	if old.ID != 0 {
		method = "PATCH"
		path = fmt.Sprintf("/%d", old.ID)
	}
	fmt.Println(api(method, path, body).URL)
	if err := binaryrelease.AttachEvidence(os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GH_TOKEN"), tag); err != nil {
		log.Fatal(err)
	}
}
