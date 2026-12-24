package main

import (
	"os"
	"strings"
	"testing"
)

func TestMissing(t *testing.T) {
	if err := validate([]byte("jobs: {}"), []string{"helm"}); err == nil || !strings.Contains(err.Error(), "missing job") {
		t.Fatal(err)
	}
}

func TestAgenticDeliveryGates(t *testing.T) {
	fixture, err := os.ReadFile("testdata/agentic-runtime.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, product := range []string{"agentic-runtime", "gondolin-image"} {
		t.Setenv("AGENTIC_PRODUCT", product)
		graph := strings.ReplaceAll(string(fixture), "agentic-runtime", product)
		if product == "gondolin-image" {
			graph = strings.ReplaceAll(graph, "settings.json", "development.json")
		}
		if err := validate([]byte(graph), []string{product}); err != nil {
			t.Fatal(err)
		}
		for _, gate := range []string{"needs.check.result", "needs.lint.result", "needs.check.outputs.build", "needs.publish.result", "needs['" + product + "'].result"} {
			for _, replacement := range []string{"true || " + gate, "needs.other.result"} {
				bad := strings.ReplaceAll(graph, gate, replacement)
				if validate([]byte(bad), []string{product}) == nil {
					t.Errorf("accepted altered %s gate for %s", gate, product)
				}
			}
		}
	}
}

func TestAgenticSelection(t *testing.T) {
	if selectsBuild(nil) || selectsBuild([]string{"README.md", "renovate.json"}) ||
		!selectsBuild([]string{"runtime/pi", "README.md"}) || !selectsBuild([]string{"deleted.sh"}) ||
		!selectsBuild([]string{".containerignore"}) {
		t.Fatal("incorrect agentic selection")
	}
}
