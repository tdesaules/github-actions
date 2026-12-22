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

	"github.com/tdesaules/github-actions/shared/agentic"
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
	media := "application/vnd.tdesaules.agent-skill.v1"
	if os.Getenv("COMPOSITE_PATH") != "" {
		media = "application/vnd.tdesaules.github-action.composite.v1"
	}
	if m.ArtifactType != media || len(m.Layers) != 1 {
		return fmt.Errorf("not a single %s archive", media)
	}
	l := m.Layers[0]
	if l.MediaType != "application/gzip" || l.Annotations["org.opencontainers.image.title"] != name+"-"+v+".tar.gz" || !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(l.Digest) || checksum != "" && l.Digest != "sha256:"+checksum {
		return fmt.Errorf("conflicting artifact: %s:%s", name, v)
	}
	return nil
}
func manifest(repo, v string) []byte {
	b, _ := read("https://ghcr.io/token?service=ghcr.io&scope=repository:"+repo+":pull", "")
	var auth struct{ Token string }
	if json.Unmarshal(b, &auth) != nil || auth.Token == "" {
		log.Fatal("missing registry token")
	}
	data, status := read("https://ghcr.io/v2/"+repo+"/manifests/"+v, auth.Token)
	if status == 404 {
		return nil
	}
	if len(data) == 0 {
		log.Fatal("empty registry manifest")
	}
	return data
}

func resolve(name, v, checksum string) string {
	repo := strings.ToLower(os.Getenv("GITHUB_REPOSITORY")) + "/" + name
	if dir := os.Getenv("COMPOSITE_PATH"); dir != "" {
		if !regexp.MustCompile(`^composites/[a-z0-9-]+(/[a-z0-9-]+)?$`).MatchString(dir) || strings.ReplaceAll(dir, "/", "-") != "composites-"+name {
			log.Fatal("invalid composite identity")
		}
		repo = strings.ToLower(os.Getenv("GITHUB_REPOSITORY")) + "/" + dir
	}
	data := manifest(repo, v)
	if data == nil {
		return ""
	}
	if e := validate(data, name, v, checksum); e != nil {
		log.Fatal(e)
	}
	return fmt.Sprintf("ghcr.io/%s@sha256:%x", repo, sha256.Sum256(data))
}
func inspectAgentic() error {
	r, err := agentic.Verify()
	if err != nil {
		return err
	}
	if os.Getenv("GH_TOKEN") == "" || r.Name != os.Getenv("AGENTIC_PRODUCT") {
		return fmt.Errorf("requires repository token and matching product")
	}
	ref := ""
	if data := manifest(os.Getenv("GITHUB_REPOSITORY"), r.Version); data != nil {
		ref, err = r.CheckManifest(data)
		if err != nil {
			return err
		}
	}
	if os.Getenv("REQUIRE_PUBLICATION") == "true" && (ref == "" || ref != os.Getenv("EXPECTED_REFERENCE")) {
		return fmt.Errorf("published tag missing or moved")
	}
	files := "[]"
	if r.Name == "gondolin-image" {
		files = fmt.Sprintf(`[{"path":%q,"sha256":%q,"media_type":"application/zstd"}]`, agentic.GuestFile, r.SHA256)
	}
	out, err := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = fmt.Fprintf(out, "existing=%s\nfiles=%s\n", ref, files)
	return err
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
	if os.Getenv("AGENTIC_PRODUCT") != "" {
		if err := inspectAgentic(); err != nil {
			log.Fatal(err)
		}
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
	if dir := os.Getenv("COMPOSITE_PATH"); dir != "" && os.Getenv("REQUIRE_PUBLICATION") == "true" {
		if name == "" || existing == "" || os.Getenv("CHECKSUM") == "" {
			log.Fatal("missing composite publication")
		}
		b, err := json.Marshal(map[string]string{"name": name, "directory": dir, "source": sources[name], "version": versions[name], "reference": existing, "archive_sha256": os.Getenv("CHECKSUM")})
		if err != nil {
			log.Fatal(err)
		}
		if err = os.WriteFile("composite-publication.json", b, 0644); err != nil {
			log.Fatal(err)
		}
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
