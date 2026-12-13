// Resolve the skill manifest set. Only an authenticated manifest 404 means absent.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 30 * time.Second}

func read(url, token string) ([]byte, int) {
	r, e := http.NewRequest("GET", url, nil)
	if e != nil {
		log.Fatal(e)
	}
	if token == "" {
		r.SetBasicAuth(os.Getenv("GITHUB_ACTOR"), os.Getenv("GH_TOKEN"))
	} else {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json")
	}
	resp, e := client.Do(r)
	if e != nil {
		log.Fatal(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 && token != "" {
		return nil, 404
	}
	if resp.StatusCode != 200 {
		log.Fatalf("GHCR returned %s for %s", resp.Status, url)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4194304))
	if e != nil {
		log.Fatal(e)
	}
	return b, 200
}
func validate(data []byte, name, v, checksum string) error {
	var m struct {
		ArtifactType string
		Layers       []struct {
			MediaType, Digest string
			Annotations       map[string]string
		}
	}
	if e := json.Unmarshal(data, &m); e != nil {
		return e
	}
	if m.ArtifactType != "application/vnd.tdesaules.agent-skill.v1" || len(m.Layers) != 1 {
		return fmt.Errorf("not a single skill archive")
	}
	l := m.Layers[0]
	if l.MediaType != "application/gzip" || l.Annotations["org.opencontainers.image.title"] != name+"-"+v+".tar.gz" || !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(l.Digest) || checksum != "" && l.Digest != "sha256:"+checksum {
		return fmt.Errorf("conflicting artifact: %s:%s", name, v)
	}
	return nil
}
func resolve(name, v, checksum string) string {
	repo := strings.ToLower(os.Getenv("GITHUB_REPOSITORY")) + "/" + name
	b, _ := read("https://ghcr.io/token?service=ghcr.io&scope=repository:"+repo+":pull", "")
	var auth struct{ Token string }
	if json.Unmarshal(b, &auth) != nil || auth.Token == "" {
		log.Fatal("missing registry token")
	}
	data, status := read("https://ghcr.io/v2/"+repo+"/manifests/"+v, auth.Token)
	if status == 404 {
		return ""
	}
	if e := validate(data, name, v, checksum); e != nil {
		log.Fatal(e)
	}
	return fmt.Sprintf("ghcr.io/%s@sha256:%x", repo, sha256.Sum256(data))
}
func parse(k string) map[string]string {
	v := map[string]string{}
	if s := os.Getenv(k); s != "" {
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			log.Fatal(err)
		}
	}
	return v
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "--tool-version" {
		fmt.Println("inspect-artifact 1")
		return
	}
	versions, sources, reused := parse("VERSIONS"), parse("SOURCES"), parse("REUSED")
	name := os.Getenv("NAME")
	target := os.Getenv("TARGET")
	tag := os.Getenv("TAG")
	selected := map[string]bool{}
	rows := []map[string]string{}
	existing := ""
	keys := []string{}
	for k := range versions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, n := range keys {
		if name != "" && name != n {
			continue
		}
		v := versions[n]
		source := sources[n]
		selected[n] = source != ""
		if tag == "" {
			continue
		}
		checksum := os.Getenv("CHECKSUM")
		if os.Getenv("COMPONENTS") != "" {
			var required map[string]bool
			if err := json.Unmarshal([]byte(os.Getenv("COMPONENTS")), &required); err != nil {
				log.Fatal(err)
			}
			if required[n] {
				var r struct {
					Name, Source, Version, SHA256 string
					Tested                        bool
				}
				b, e := os.ReadFile("qualified/qualified-" + n + "/receipt.json")
				if e != nil || json.Unmarshal(b, &r) != nil || r.Name != n || r.Source != source || r.Version != v || !r.Tested || r.SHA256 == "" {
					log.Fatal("missing or stale receipt: ", n)
				}
				checksum = r.SHA256
			} else if reused[n] == "" {
				log.Fatal("unexpected reuse: ", n)
			}
		}
		ref := resolve(n, v, checksum)
		if ref == "" && os.Getenv("COMPONENTS") != "" {
			log.Fatal("missing publication: ", n)
		}
		if old := reused[n]; old != "" && ref != old {
			log.Fatal("digest changed: ", n)
		}
		if ref != "" {
			reused[n] = ref
		}
		if name != "" {
			existing = ref
		}
		selected[n] = source == target || ref == ""
		if selected[n] {
			rows = append(rows, map[string]string{"name": n, "version": v, "source": source})
		}
	}
	if name != "" && versions[name] == "" {
		log.Fatal("unknown component")
	}
	if name == "" && os.Getenv("COMPONENTS") == "" {
		var choices []string
		for _, n := range keys {
			if selected[n] {
				choices = append(choices, n)
			}
		}
		text := fmt.Sprintf("### Qualification plan\n\nSource: `%s` · %d discovered · %d selected · %d publication jobs\n\n",
			target, len(keys), len(choices), len(rows))
		if len(choices) > 0 {
			text += "Selected: " + strings.Join(choices, ", ") + "\n"
		}
		fmt.Print(text)
		if path := os.Getenv("GITHUB_STEP_SUMMARY"); path != "" {
			if file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600); err == nil {
				fmt.Fprint(file, text)
				file.Close()
			}
		}
	}
	f, e := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	for k, v := range map[string]any{"components": selected, "matrix": map[string]any{"include": rows}, "reused": reused, "existing": existing, "publish": len(rows) > 0} {
		s, ok := v.(string)
		if !ok {
			b, _ := json.Marshal(v)
			s = string(b)
		}
		if _, e = fmt.Fprintln(f, k+"="+s); e != nil {
			log.Fatal(e)
		}
	}
}
