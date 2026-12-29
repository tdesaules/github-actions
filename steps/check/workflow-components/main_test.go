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

func TestPortableSourceSelectionAndRelease(t *testing.T) {
	t.Setenv("SOURCE_COMPONENT", "pi-team")
	if selectsBuild([]string{"README.md"}) || !selectsBuild([]string{"agents/removed.md"}) ||
		!selectsBuild([]string{"coordinators/_shared.md"}) || !selectsBuild([]string{"tests/run.py"}) {
		t.Fatal("wrong team qualification selection")
	}
	fixture, err := os.ReadFile("testdata/agentic-runtime.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(fixture), "agentic-runtime", "pi-team")
	front, rest, ok := strings.Cut(text, "\n  publish:")
	_, tail, found := strings.Cut(rest, "\n  release:")
	if !ok || !found {
		t.Fatal("missing image delivery jobs")
	}
	graph := strings.NewReplacer("/agentic/build@", "/qualify-source@", "/agentic/", "/",
		"      - id: plan\n", "      - id: plan\n        with:\n          component: pi-team\n",
		"          artifact-id:", "          component: pi-team\n          artifact-id:",
		", publish]", "]", " && needs.publish.result == 'success'", "", "          reference: ${{ needs.publish.outputs.reference }}\n", "").
		Replace(front + "\n  release:" + tail)
	check := func(body string) error { return validate([]byte(body), []string{"pi-team"}) }
	if err := check(graph); err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"needs['pi-team'].result", "needs['pi-team'].outputs.artifact-id",
		"needs.check.outputs.tag", "/qualify-source@", "/composites/release@"} {
		if check(strings.ReplaceAll(graph, needle, "wrong")) == nil {
			t.Fatal("accepted incorrect", needle)
		}
	}
	t.Setenv("SOURCE_COMPONENT", "recipes")
	if err := validate([]byte(strings.ReplaceAll(graph, "pi-team", "recipes")), []string{"recipes"}); err != nil {
		t.Fatal(err)
	}
}

func TestSourceLintLists(t *testing.T) {
	data, err := sourceLint(`{"actionlint":[],"markdownlint":["agents/a.md"],"ruff":["test.py"]}`)
	if err != nil || string(data) != `{"markdownlint":["agents/a.md"],"python":["test.py"]}` {
		t.Fatal(string(data), err)
	}
	if _, err := sourceLint("null"); err == nil {
		t.Fatal("accepted missing selection")
	}
}
