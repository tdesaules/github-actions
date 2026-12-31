package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/tdesaules/github-actions/shared/catalog"
)

func TestRestoredPairPublicationOutputs(t *testing.T) {
	components := []catalog.Component{
		{Name: "short-long", Image: "long"},
		{Name: "short", Image: "short"},
		{Name: "other", Image: "other"},
	}
	var plan matrix
	for _, c := range components {
		for _, arch := range []string{"amd64", "arm64"} {
			plan.Include = append(plan.Include, job{Image: c.Image, Arch: arch})
		}
	}
	for _, mode := range []string{"prepare", "release"} {
		for _, reuse := range []bool{false, true} {
			path := t.TempDir() + "/output"
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GITHUB_OUTPUT", path)
			verified := map[string]bool{"long": reuse, "other": reuse}
			if err := emitProducts(components, plan, mode, "", nil, false, false, false, verified); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			values := map[string]string{}
			for line := range strings.Lines(string(data)) {
				k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
				values[k] = v
			}
			marker, exists := values["reused-products"]
			if !exists || (!reuse && marker != "") || (reuse && marker != "|step-other|step-short-long|") {
				t.Fatal("wrong restored set", values)
			}
			var products map[string]matrix
			var publication struct{ Include []struct{ Image string } }
			if json.Unmarshal([]byte(values["products"]), &products) != nil ||
				json.Unmarshal([]byte(values["publication"]), &publication) != nil ||
				len(publication.Include) != len(components) {
				t.Fatal("incomplete publication matrix", values)
			}
			for _, c := range components {
				inTests := len(products[c.Scope()].Include) == 2
				inProof := strings.Contains(marker, "|"+c.Scope()+"|")
				if inTests == inProof || inProof != verified[c.Image] {
					t.Fatal("expected exactly one qualification path", c.Scope())
				}
			}
		}
	}
}

func TestRejectInvalidReuse(t *testing.T) {
	c := []catalog.Component{{Name: "example", Image: "example"}}
	amd := job{Image: "example", Arch: "amd64"}
	arm := job{Image: "example", Arch: "arm64"}
	for _, rows := range [][]job{nil, {amd}, {amd, amd}, {amd, {Image: "example", Arch: "other"}},
		{amd, {Image: "example", Arch: "arm64", Rebuild: true}}, {amd, arm}} {
		mode := "release"
		if len(rows) == 2 && rows[1].Arch == "arm64" && !rows[1].Rebuild {
			mode = "development"
		}
		if err := emitProducts(c, matrix{Include: rows}, mode, "", nil, false, false, false, map[string]bool{"example": true}); err == nil {
			t.Fatal("accepted invalid proof", rows)
		}
	}
}
