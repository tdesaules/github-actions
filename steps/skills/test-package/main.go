package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

type receipt struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"`
	Tested  bool   `json:"tested"`
	SHA     string `json:"sha256"`
}

func verify(data []byte, tree string) error {
	z, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return e
	}
	defer z.Close()
	ar := tar.NewReader(z)
	if tree == "" {
		return fmt.Errorf("empty source")
	}
	for _, row := range strings.Split(strings.TrimSuffix(tree, "\x00"), "\x00") {
		meta, path, _ := strings.Cut(row, "\t")
		fields := strings.Fields(meta)
		h, e := ar.Next()
		if e != nil {
			return e
		}
		if h.Typeflag != tar.TypeReg || h.Name != path || fmt.Sprintf("100%o", h.Mode) != fields[0] {
			return fmt.Errorf("unexpected entry %s", h.Name)
		}
		want, e := exec.Command("git", "cat-file", "blob", fields[2]).Output()
		if e != nil {
			return e
		}
		got, e := io.ReadAll(io.LimitReader(ar, int64(len(want)+1)))
		if e != nil || !bytes.Equal(got, want) {
			return fmt.Errorf("content mismatch %s", path)
		}
	}
	if _, e = ar.Next(); e != io.EOF {
		return fmt.Errorf("unexpected archive member")
	}
	_, e = io.Copy(io.Discard, z)
	return e
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("test-package 1")
		return
	}
	var r receipt
	b, e := os.ReadFile("packages/receipt.json")
	if e != nil || json.Unmarshal(b, &r) != nil || r.Name != os.Getenv("NAME") || r.Version != os.Getenv("VERSION") || r.Source != os.Getenv("SOURCE") {
		log.Fatal("wrong package receipt")
	}
	dir := os.Getenv("COMPOSITE_PATH")
	if dir == "" {
		dir = r.Name
	} else if !regexp.MustCompile(`^composites/[a-z0-9-]+(/[a-z0-9-]+)?$`).MatchString(dir) || strings.ReplaceAll(dir, "/", "-") != "composites-"+r.Name {
		log.Fatal("invalid composite path")
	}
	path := r.Name + "-" + r.Version + ".tar.gz"
	data, e := os.ReadFile("packages/" + path)
	if e != nil {
		log.Fatal(e)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	if os.Getenv("GITHUB_JOB") == "publish" && os.Getenv("COMPOSITE_PATH") == "" {
		if !r.Tested || r.SHA != sum {
			log.Fatal("unqualified or corrupt package")
		}
	} else {
		if os.Getenv("GITHUB_JOB") == "publish" && (!r.Tested || r.SHA != sum) {
			log.Fatal("unqualified or corrupt composite")
		}
		tree, e := exec.Command("git", "ls-tree", "-rz", r.Source, "--", dir).Output()
		if e != nil {
			log.Fatal(e)
		}
		if e = verify(data, string(tree)); e != nil {
			log.Fatal(e)
		}
		r.SHA = sum
		r.Tested = true
		b, _ = json.Marshal(r)
		if e = os.WriteFile("packages/receipt.json", b, 0644); e != nil {
			log.Fatal(e)
		}
	}
	files, _ := json.Marshal([]map[string]string{{"path": path, "sha256": sum, "media_type": "application/gzip"}})
	f, e := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	fmt.Fprintf(f, "files=%s\nsha256=%s\n", files, sum)
}
